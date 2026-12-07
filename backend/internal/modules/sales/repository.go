package sales

import (
	"strings"
	"time"

	"github.com/businessos/backend/internal/modules/invoices"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InventoryMover interface {
	RecordMovementTx(tx *gorm.DB, businessID, productID uuid.UUID, movementType string, quantity int64, note string) error
}

type Repository interface {
	CreateSale(sale *Sale, lineItems []SaleLineItem, inventory InventoryMover, customers CustomerCharger) error
	FindByID(id, businessID uuid.UUID) (*Sale, error)
	List(businessID uuid.UUID, filter ListFilter) ([]Sale, error)
	ConvertQuotation(quotationID, businessID uuid.UUID, target SaleType, dueDate *time.Time, inventory InventoryMover, customers CustomerCharger) (*Sale, error)
	UpdateQuotationStatus(id, businessID uuid.UUID, status QuotationStatus) (*Sale, error)
}

type CustomerCharger interface {
	ChargeCreditTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) CreateSale(sale *Sale, lineItems []SaleLineItem, inventory InventoryMover, customers CustomerCharger) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return r.insertSaleTx(tx, sale, lineItems, inventory, customers)
	})
}

// insertSaleTx persists a sale and its side effects (stock, credit, invoice) in
// the caller's transaction. Quotations move no stock and create no invoice.
func (r *repository) insertSaleTx(tx *gorm.DB, sale *Sale, lineItems []SaleLineItem, inventory InventoryMover, customers CustomerCharger) error {
	if err := tx.Create(sale).Error; err != nil {
		return err
	}

	for i := range lineItems {
		lineItems[i].SaleID = sale.ID
		if err := tx.Create(&lineItems[i]).Error; err != nil {
			return err
		}

		// A quotation is not a completed sale: it reserves nothing and
		// moves no stock. Only cash and credit sales decrement inventory.
		if sale.SaleType == SaleTypeQuotation {
			continue
		}

		err := inventory.RecordMovementTx(
			tx,
			sale.BusinessID,
			lineItems[i].ProductID,
			"sale",
			lineItems[i].Quantity,
			"sale "+sale.ID.String(),
		)
		if err != nil {
			return err
		}
	}

	// Only a credit sale puts the balance on the customer's account.
	if sale.SaleType == SaleTypeCredit && sale.CustomerID != nil {
		if err := customers.ChargeCreditTx(tx, sale.BusinessID, *sale.CustomerID, sale.TotalAmount); err != nil {
			return err
		}
	}

	if sale.SaleType != SaleTypeQuotation {
		issueDate := sale.CreatedAt
		if issueDate.IsZero() {
			issueDate = time.Now()
		}
		dueDate := issueDate
		if sale.InvoiceDueDate != nil {
			dueDate = *sale.InvoiceDueDate
		} else if sale.SaleType == SaleTypeCredit {
			dueDate = issueDate.AddDate(0, 0, 30)
		}
		invoice, err := invoices.CreateForSaleTx(tx, invoices.CreateForSaleInput{
			BusinessID: sale.BusinessID,
			SaleID:     sale.ID,
			CustomerID: sale.CustomerID,
			SaleType:   string(sale.SaleType),
			IssueDate:  issueDate,
			DueDate:    dueDate,
			Subtotal:   sale.TotalAmount + sale.Discount,
			Discount:   sale.Discount,
			Total:      sale.TotalAmount,
		})
		if err != nil {
			return err
		}
		sale.Invoice = invoice
	}

	return nil
}

// ConvertQuotation atomically turns a quotation into a cash or credit sale,
// copying its line items, prices and discount verbatim, and records the link
// in both directions. The quotation is marked accepted on success.
func (r *repository) ConvertQuotation(quotationID, businessID uuid.UUID, target SaleType, dueDate *time.Time, inventory InventoryMover, customers CustomerCharger) (*Sale, error) {
	var child *Sale
	now := time.Now()

	err := r.db.Transaction(func(tx *gorm.DB) error {
		var quotation Sale
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND business_id = ?", quotationID, businessID).
			First(&quotation).Error
		if err != nil {
			return ErrQuotationNotFound
		}
		if quotation.SaleType != SaleTypeQuotation {
			return ErrNotAQuotation
		}
		if quotation.ConvertedSaleID != nil {
			return ErrAlreadyConverted
		}
		if quotation.EffectiveStatusAt(now) == string(QuotationExpired) {
			return ErrQuotationExpired
		}
		if target == SaleTypeCredit && quotation.CustomerID == nil {
			return ErrCreditNeedsCustomer
		}

		var lines []SaleLineItem
		if err := tx.Where("sale_id = ?", quotation.ID).
			Order("created_at asc, id asc").
			Find(&lines).Error; err != nil {
			return err
		}
		if len(lines) == 0 {
			return ErrEmptySale
		}

		childLines := make([]SaleLineItem, len(lines))
		for i, line := range lines {
			childLines[i] = SaleLineItem{
				ProductID: line.ProductID,
				Quantity:  line.Quantity,
				UnitPrice: line.UnitPrice,
				UnitCost:  line.UnitCost,
				Subtotal:  line.Subtotal,
			}
		}

		child = &Sale{
			BusinessID:        quotation.BusinessID,
			CustomerID:        quotation.CustomerID,
			SaleType:          target,
			Discount:          quotation.Discount,
			Note:              quotation.Note,
			TotalAmount:       quotation.TotalAmount,
			CreatedAt:         now,
			InvoiceDueDate:    dueDate,
			SourceQuotationID: &quotation.ID,
		}

		if err := r.insertSaleTx(tx, child, childLines, inventory, customers); err != nil {
			if isUniqueViolation(err) {
				return ErrAlreadyConverted
			}
			return err
		}
		child.LineItems = childLines

		// Reserve the conversion on the quotation. If another transaction got
		// here first, converted_sale_id is already set and this affects no rows.
		res := tx.Model(&Sale{}).
			Where("id = ? AND business_id = ? AND converted_sale_id IS NULL", quotation.ID, businessID).
			Updates(map[string]any{
				"status":            string(QuotationAccepted),
				"converted_sale_id": child.ID,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrAlreadyConverted
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	if err := r.fillProductNames([]*Sale{child}, businessID); err != nil {
		return nil, err
	}
	r.applyCustomerNames([]*Sale{child})
	child.applyEffectiveStatus(time.Now())
	return child, nil
}

// UpdateQuotationStatus advances draft -> sent -> accepted. It never modifies a
// converted quotation and never resurrects an expired one.
func (r *repository) UpdateQuotationStatus(id, businessID uuid.UUID, status QuotationStatus) (*Sale, error) {
	var updated Sale
	now := time.Now()

	err := r.db.Transaction(func(tx *gorm.DB) error {
		var quotation Sale
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND business_id = ?", id, businessID).
			First(&quotation).Error; err != nil {
			return ErrQuotationNotFound
		}
		if quotation.SaleType != SaleTypeQuotation {
			return ErrNotAQuotation
		}
		if quotation.ConvertedSaleID != nil {
			return ErrAlreadyConverted
		}
		if quotation.EffectiveStatusAt(now) == string(QuotationExpired) {
			return ErrQuotationExpired
		}
		current := QuotationStatus("")
		if quotation.Status != nil {
			current = *quotation.Status
		}
		if !validQuotationTransition(current, status) {
			return ErrInvalidStatusTransition
		}
		if err := tx.Model(&Sale{}).
			Where("id = ? AND business_id = ?", id, businessID).
			Update("status", string(status)).Error; err != nil {
			return err
		}
		quotation.Status = &status
		updated = quotation
		return nil
	})
	if err != nil {
		return nil, err
	}

	updated.applyEffectiveStatus(time.Now())
	return &updated, nil
}

// validQuotationTransition allows only forward moves: draft -> sent ->
// accepted. No recall, no skipping straight from draft to accepted.
func validQuotationTransition(from, to QuotationStatus) bool {
	switch from {
	case QuotationDraft:
		return to == QuotationSent
	case QuotationSent:
		return to == QuotationAccepted
	case QuotationAccepted, QuotationExpired:
		return false
	default:
		return false
	}
}

func (r *repository) FindByID(id, businessID uuid.UUID) (*Sale, error) {
	var sale Sale
	err := r.db.Preload("LineItems").
		Where("id = ? AND business_id = ?", id, businessID).
		First(&sale).Error
	if err != nil {
		return nil, err
	}
	if err := r.fillProductNames([]*Sale{&sale}, businessID); err != nil {
		return nil, err
	}
	r.applyCustomerNames([]*Sale{&sale})
	sale.applyEffectiveStatus(time.Now())
	return &sale, nil
}

func (r *repository) List(businessID uuid.UUID, filter ListFilter) ([]Sale, error) {
	query := r.db.Preload("LineItems").Where("business_id = ?", businessID)
	if filter.SaleType != "" {
		query = query.Where("sale_type = ?", filter.SaleType)
	}
	if filter.Status != "" {
		now := time.Now()
		switch filter.Status {
		case QuotationExpired:
			query = query.Where("status IN ? AND valid_until IS NOT NULL AND valid_until < ?",
				[]string{string(QuotationDraft), string(QuotationSent)}, now)
		case QuotationDraft, QuotationSent:
			query = query.Where("status = ? AND (valid_until IS NULL OR valid_until >= ?)", string(filter.Status), now)
		case QuotationAccepted:
			query = query.Where("status = ?", string(QuotationAccepted))
		}
	}

	var sales []Sale
	if err := query.Order("created_at desc").Find(&sales).Error; err != nil {
		return nil, err
	}
	refs := make([]*Sale, len(sales))
	for i := range sales {
		refs[i] = &sales[i]
	}
	if err := r.fillProductNames(refs, businessID); err != nil {
		return nil, err
	}
	r.applyCustomerNames(refs)
	now := time.Now()
	for i := range sales {
		sales[i].applyEffectiveStatus(now)
	}
	return sales, nil
}

// fillProductNames adds the current product name to each line item so sale
// responses (and the audit snapshots built from them) show what was sold, not
// just a product id.
func (r *repository) fillProductNames(sales []*Sale, businessID uuid.UUID) error {
	ids := make([]uuid.UUID, 0)
	seen := make(map[uuid.UUID]struct{})
	for _, sale := range sales {
		for _, item := range sale.LineItems {
			if _, ok := seen[item.ProductID]; ok {
				continue
			}
			seen[item.ProductID] = struct{}{}
			ids = append(ids, item.ProductID)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	var products []struct {
		ID   uuid.UUID
		Name string
	}
	if err := r.db.Table("products").
		Select("id, name").
		Where("business_id = ? AND id IN ?", businessID, ids).
		Scan(&products).Error; err != nil {
		return err
	}
	names := make(map[uuid.UUID]string, len(products))
	for _, product := range products {
		names[product.ID] = product.Name
	}
	for _, sale := range sales {
		for i := range sale.LineItems {
			sale.LineItems[i].ProductName = names[sale.LineItems[i].ProductID]
		}
	}
	return nil
}

// applyCustomerNames fills the customer name for sales that reference one, so
// quotation lists and detail views can show who the quote is for.
func (r *repository) applyCustomerNames(sales []*Sale) {
	ids := make([]uuid.UUID, 0)
	seen := make(map[uuid.UUID]struct{})
	for _, sale := range sales {
		if sale.CustomerID == nil {
			continue
		}
		if _, ok := seen[*sale.CustomerID]; ok {
			continue
		}
		seen[*sale.CustomerID] = struct{}{}
		ids = append(ids, *sale.CustomerID)
	}
	if len(ids) == 0 {
		return
	}

	var customers []struct {
		ID   uuid.UUID
		Name string
	}
	if err := r.db.Table("customers").Select("id, name").Where("id IN ?", ids).Scan(&customers).Error; err != nil {
		return
	}
	names := make(map[uuid.UUID]string, len(customers))
	for _, customer := range customers {
		names[customer.ID] = customer.Name
	}
	for _, sale := range sales {
		if sale.CustomerID != nil {
			sale.CustomerName = names[*sale.CustomerID]
		}
	}
}

// isUniqueViolation reports whether err is a PostgreSQL unique-constraint
// violation, used to translate a lost double-conversion race.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "23505") || strings.Contains(message, "ux_sales_source_quotation")
}
