package taxrates

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrTaxRateNotFound = errors.New("tax rate not found")

type Repository interface {
	Create(rate *TaxRate) error
	FindByID(id, businessID uuid.UUID) (*TaxRate, error)
	List(businessID uuid.UUID) ([]TaxRate, error)
	Update(rate *TaxRate) error
	Deactivate(id, businessID uuid.UUID) error
	FindDefault(businessID uuid.UUID, kind Kind) (*TaxRate, error)
	DefaultRate(businessID uuid.UUID, kind Kind) (int64, error)
}

type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) Create(rate *TaxRate) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if rate.IsDefault {
			if err := clearDefaultTx(tx, rate.BusinessID, rate.Kind); err != nil {
				return err
			}
		}
		return tx.Create(rate).Error
	})
}

func (r *repository) FindByID(id, businessID uuid.UUID) (*TaxRate, error) {
	var rate TaxRate
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&rate).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaxRateNotFound
		}
		return nil, err
	}
	return &rate, nil
}

func (r *repository) List(businessID uuid.UUID) ([]TaxRate, error) {
	var rates []TaxRate
	if err := r.db.Where("business_id = ?", businessID).
		Order("kind asc, is_default desc, name asc").
		Find(&rates).Error; err != nil {
		return nil, err
	}
	return rates, nil
}

func (r *repository) Update(rate *TaxRate) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if rate.IsDefault {
			if err := clearDefaultTx(tx, rate.BusinessID, rate.Kind); err != nil {
				return err
			}
		}
		return tx.Save(rate).Error
	})
}

func (r *repository) Deactivate(id, businessID uuid.UUID) error {
	result := r.db.Model(&TaxRate{}).
		Where("id = ? AND business_id = ?", id, businessID).
		Updates(map[string]any{"active": false, "is_default": false})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrTaxRateNotFound
	}
	return nil
}

func (r *repository) FindDefault(businessID uuid.UUID, kind Kind) (*TaxRate, error) {
	var rate TaxRate
	err := r.db.Where("business_id = ? AND kind = ? AND is_default AND active", businessID, kind).
		First(&rate).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTaxRateNotFound
	}
	if err != nil {
		return nil, err
	}
	return &rate, nil
}

func (r *repository) DefaultRate(businessID uuid.UUID, kind Kind) (int64, error) {
	rate, err := r.FindDefault(businessID, kind)
	if errors.Is(err, ErrTaxRateNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return rate.RateBps, nil
}

func clearDefaultTx(tx *gorm.DB, businessID uuid.UUID, kind Kind) error {
	return tx.Model(&TaxRate{}).
		Where("business_id = ? AND kind = ? AND is_default", businessID, kind).
		Update("is_default", false).Error
}
