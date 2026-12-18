package products

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository isolates DB access for the products module — same pattern
// as auth and business.
type Repository interface {
	Create(p *Product) error
	FindByID(id, businessID uuid.UUID) (*Product, error)
	List(businessID uuid.UUID) ([]Product, error)
	Update(p *Product) error
	Delete(id, businessID uuid.UUID) error
	GetPricing(businessID, productID uuid.UUID) (Pricing, error)
	FindByBarcode(businessID uuid.UUID, barcode string) (*Product, error)
	BarcodeExists(businessID uuid.UUID, barcode string, excludeID uuid.UUID) (bool, error)
	ValidateTaxRate(businessID, taxRateID uuid.UUID) (bool, error)
	UpdateCostPriceTx(tx *gorm.DB, businessID, productID uuid.UUID, costPrice int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(p *Product) error {
	return r.db.Create(p).Error
}

func (r *repository) FindByID(id, businessID uuid.UUID) (*Product, error) {
	var p Product
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&p).Error; err != nil {
		return nil, err
	}
	if err := r.enrichTax([]*Product{&p}, businessID); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *repository) GetPricing(businessID, productID uuid.UUID) (Pricing, error) {
	var p Product
	err := r.db.Select("name", "category", "price", "cost_price", "tax_rate_id", "price_includes_tax").
		Where("id = ? AND business_id = ?", productID, businessID).
		First(&p).Error
	if err != nil {
		return Pricing{}, err
	}
	pricing := Pricing{
		Name:             p.Name,
		Category:         p.Category,
		Price:            p.Price,
		CostPrice:        p.CostPrice,
		TaxRateID:        p.TaxRateID,
		PriceIncludesTax: p.PriceIncludesTax,
	}
	if err := r.enrichTax([]*Product{&p}, businessID); err != nil {
		return Pricing{}, err
	}
	pricing.TaxName = p.TaxName
	pricing.TaxRateBps = p.TaxRateBps
	return pricing, nil
}

func (r *repository) FindByBarcode(businessID uuid.UUID, barcode string) (*Product, error) {
	var p Product
	err := r.db.Where("business_id = ? AND barcode = ?", businessID, barcode).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrBarcodeNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := r.enrichTax([]*Product{&p}, businessID); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *repository) BarcodeExists(businessID uuid.UUID, barcode string, excludeID uuid.UUID) (bool, error) {
	query := r.db.Model(&Product{}).
		Where("business_id = ? AND barcode = ?", businessID, barcode)
	if excludeID != uuid.Nil {
		query = query.Where("id <> ?", excludeID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *repository) ValidateTaxRate(businessID, taxRateID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.Table("tax_rates").
		Where("id = ? AND business_id = ? AND kind = ? AND active", taxRateID, businessID, "vat").
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

type taxRateRow struct {
	ID      uuid.UUID
	Name    string
	RateBps int64
	Active  bool
}

// enrichTax fills the derived tax fields. A product without an explicit rate
// uses the business default VAT rate so a single default applies to the whole
// catalogue; an explicit rate always wins, including an inactive one so a
// deactivated rate does not silently change prices.
func (r *repository) enrichTax(products []*Product, businessID uuid.UUID) error {
	ids := make([]uuid.UUID, 0)
	seen := make(map[uuid.UUID]struct{})
	for _, p := range products {
		if p.TaxRateID == nil {
			continue
		}
		if _, ok := seen[*p.TaxRateID]; ok {
			continue
		}
		seen[*p.TaxRateID] = struct{}{}
		ids = append(ids, *p.TaxRateID)
	}
	rates := make(map[uuid.UUID]taxRateRow, len(ids))
	if len(ids) > 0 {
		var rows []taxRateRow
		if err := r.db.Table("tax_rates").Select("id, name, rate_bps, active").
			Where("business_id = ? AND id IN ?", businessID, ids).Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			rates[row.ID] = row
		}
	}
	var defaultRate *taxRateRow
	var row taxRateRow
	if err := r.db.Table("tax_rates").Select("id, name, rate_bps, active").
		Where("business_id = ? AND kind = ? AND is_default AND active", businessID, "vat").
		First(&row).Error; err == nil {
		defaultRate = &row
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	for _, p := range products {
		var selected *taxRateRow
		if p.TaxRateID != nil {
			if rate, ok := rates[*p.TaxRateID]; ok {
				selected = &rate
			}
		}
		if selected == nil {
			selected = defaultRate
		}
		if selected != nil {
			p.TaxName = selected.Name
			p.TaxRateBps = selected.RateBps
			p.TaxActive = selected.Active
		}
	}
	return nil
}

func (r *repository) UpdateCostPriceTx(tx *gorm.DB, businessID, productID uuid.UUID, costPrice int64) error {
	result := tx.Model(&Product{}).Where("id = ? AND business_id = ?", productID, businessID).Update("cost_price", costPrice)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *repository) List(businessID uuid.UUID) ([]Product, error) {
	var products []Product
	if err := r.db.Where("business_id = ?", businessID).Order("created_at desc").Find(&products).Error; err != nil {
		return nil, err
	}
	refs := make([]*Product, len(products))
	for i := range products {
		refs[i] = &products[i]
	}
	if err := r.enrichTax(refs, businessID); err != nil {
		return nil, err
	}
	return products, nil
}

func (r *repository) Update(p *Product) error {
	return r.db.Save(p).Error
}

func (r *repository) Delete(id, businessID uuid.UUID) error {
	return r.db.Where("id = ? AND business_id = ?", id, businessID).Delete(&Product{}).Error
}
