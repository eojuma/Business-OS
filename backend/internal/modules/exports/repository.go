package exports

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository streams export rows straight from PostgreSQL so large exports do
// not need to be held in memory.
type Repository interface {
	Currency(ctx context.Context, businessID uuid.UUID) (string, error)
	StreamProducts(ctx context.Context, businessID uuid.UUID, filter ProductFilter, emit func(ProductRow) error) error
	StreamSales(ctx context.Context, businessID uuid.UUID, filter SalesFilter, emit func(SaleRow) error) error
	StreamPurchases(ctx context.Context, businessID uuid.UUID, filter PurchaseFilter, emit func(PurchaseRow) error) error
	StreamCustomers(ctx context.Context, businessID uuid.UUID, filter CustomerFilter, emit func(CustomerRow) error) error
	StreamSuppliers(ctx context.Context, businessID uuid.UUID, filter SupplierFilter, emit func(SupplierRow) error) error
	StreamExpenses(ctx context.Context, businessID uuid.UUID, filter ExpenseFilter, emit func(ExpenseRow) error) error
}

type repository struct {
	db *gorm.DB
}

// NewRepository creates an exports repository.
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Currency(ctx context.Context, businessID uuid.UUID) (string, error) {
	var business struct {
		Currency string
	}
	if err := r.db.WithContext(ctx).Table("businesses").
		Select("currency").
		Where("id = ?", businessID).
		Take(&business).Error; err != nil {
		return "", err
	}
	return business.Currency, nil
}

func (r *repository) StreamProducts(ctx context.Context, businessID uuid.UUID, filter ProductFilter, emit func(ProductRow) error) error {
	query := r.db.WithContext(ctx).Table("products p").
		Select(`p.id, p.name, p.category, p.unit, p.price, p.cost_price, p.sku, p.barcode,
			COALESCE(s.name, '') AS supplier_name, p.reorder_point, p.reorder_quantity,
			COALESCE(tr.name, '') AS tax_name, COALESCE(tr.rate_bps, 0) AS tax_rate_bps,
			p.price_includes_tax, p.created_at, p.updated_at`).
		Joins("LEFT JOIN suppliers s ON s.id = p.supplier_id").
		Joins("LEFT JOIN tax_rates tr ON tr.id = p.tax_rate_id").
		Where("p.business_id = ?", businessID)
	if filter.Search != "" {
		term := "%" + escapeLike(strings.ToLower(filter.Search)) + "%"
		query = query.Where(
			`LOWER(p.name) LIKE ? ESCAPE '\' OR LOWER(p.category) LIKE ? ESCAPE '\' OR LOWER(p.sku) LIKE ? ESCAPE '\' OR LOWER(p.barcode) LIKE ? ESCAPE '\'`,
			term, term, term, term,
		)
	}
	return streamRows(query.Order("p.name ASC, p.id ASC"), emit)
}

func (r *repository) StreamSales(ctx context.Context, businessID uuid.UUID, filter SalesFilter, emit func(SaleRow) error) error {
	query := r.db.WithContext(ctx).Table("sales s").
		Select(`s.id, s.created_at, s.sale_type, COALESCE(s.status, '') AS status, s.valid_until,
			COALESCE(i.invoice_number, '') AS invoice_number, COALESCE(c.name, '') AS customer_name,
			COALESCE(c.phone, '') AS customer_phone, COALESCE(l.name, '') AS location_name,
			s.total_amount, s.tax_amount, s.discount, s.promo_code,
			s.rule_discount, s.promo_discount, s.loyalty_discount, s.manual_discount,
			s.loyalty_points_redeemed, s.loyalty_points_earned, s.note`).
		Joins("LEFT JOIN customers c ON c.id = s.customer_id").
		Joins("LEFT JOIN locations l ON l.id = s.location_id").
		Joins("LEFT JOIN invoices i ON i.sale_id = s.id").
		Where("s.business_id = ?", businessID)
	if filter.SaleType != "" {
		query = query.Where("s.sale_type = ?", filter.SaleType)
	}
	if filter.LocationID != nil {
		query = query.Where("s.location_id = ?", *filter.LocationID)
	}
	if filter.CustomerID != nil {
		query = query.Where("s.customer_id = ?", *filter.CustomerID)
	}
	if filter.From != nil {
		query = query.Where("s.created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("s.created_at <= ?", *filter.To)
	}
	query = applySaleStatusFilter(query, filter.Status, time.Now())
	return streamRows(query.Order("s.created_at DESC, s.id DESC"), emit)
}

// applySaleStatusFilter mirrors the sales list: expired is derived from the
// validity date rather than stored.
func applySaleStatusFilter(query *gorm.DB, status string, now time.Time) *gorm.DB {
	switch status {
	case "":
		return query
	case "expired":
		return query.Where(
			"s.status IN ? AND s.valid_until IS NOT NULL AND s.valid_until < ?",
			[]string{"draft", "sent"}, now,
		)
	case "draft", "sent":
		return query.Where(
			"s.status = ? AND (s.valid_until IS NULL OR s.valid_until >= ?)",
			status, now,
		)
	case "accepted":
		return query.Where("s.status = ?", status)
	default:
		return query
	}
}

func (r *repository) StreamPurchases(ctx context.Context, businessID uuid.UUID, filter PurchaseFilter, emit func(PurchaseRow) error) error {
	query := r.db.WithContext(ctx).Table("purchases p").
		Select(`p.id, p.po_number, p.created_at, COALESCE(l.name, '') AS location_name,
			COALESCE(s.name, '') AS supplier_name, p.status, p.source, p.total_amount,
			p.tax_amount, p.withholding_tax_amount, p.amount_paid, p.expected_at,
			p.due_date, p.received_at, p.note`).
		Joins("LEFT JOIN suppliers s ON s.id = p.supplier_id").
		Joins("LEFT JOIN locations l ON l.id = p.location_id").
		Where("p.business_id = ?", businessID)
	if filter.Status != "" {
		query = query.Where("p.status = ?", filter.Status)
	}
	if filter.SupplierID != nil {
		query = query.Where("p.supplier_id = ?", *filter.SupplierID)
	}
	if filter.LocationID != nil {
		query = query.Where("p.location_id = ?", *filter.LocationID)
	}
	if filter.From != nil {
		query = query.Where("p.created_at >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("p.created_at <= ?", *filter.To)
	}
	if filter.PONumber != "" {
		query = query.Where("p.po_number = ?", filter.PONumber)
	}
	return streamRows(query.Order("p.created_at DESC, p.id DESC"), emit)
}

func (r *repository) StreamCustomers(ctx context.Context, businessID uuid.UUID, filter CustomerFilter, emit func(CustomerRow) error) error {
	query := r.db.WithContext(ctx).Table("customers c").
		Select("c.id, c.name, c.phone, c.email, c.balance, c.credit_limit, c.credit_hold, c.reminders_opt_out, c.created_at, c.updated_at").
		Where("c.business_id = ?", businessID)
	if filter.Search != "" {
		term := "%" + escapeLike(strings.ToLower(filter.Search)) + "%"
		query = query.Where(
			`LOWER(c.name) LIKE ? ESCAPE '\' OR LOWER(c.phone) LIKE ? ESCAPE '\' OR LOWER(c.email) LIKE ? ESCAPE '\'`,
			term, term, term,
		)
	}
	return streamRows(query.Order("c.name ASC, c.id ASC"), emit)
}

func (r *repository) StreamSuppliers(ctx context.Context, businessID uuid.UUID, filter SupplierFilter, emit func(SupplierRow) error) error {
	query := r.db.WithContext(ctx).Table("suppliers s").
		Select(`s.id, s.name, s.phone, s.email, s.address, s.outstanding_balance,
			s.payment_terms, s.due_date, s.last_received_at, s.quality_rating,
			s.quality_note, s.deleted_at, s.created_at, s.updated_at`).
		Where("s.business_id = ?", businessID)
	if !filter.IncludeArchived {
		query = query.Where("s.deleted_at IS NULL")
	}
	if filter.Search != "" {
		term := "%" + escapeLike(strings.ToLower(filter.Search)) + "%"
		query = query.Where(
			`LOWER(s.name) LIKE ? ESCAPE '\' OR LOWER(s.phone) LIKE ? ESCAPE '\' OR LOWER(s.email) LIKE ? ESCAPE '\'`,
			term, term, term,
		)
	}
	return streamRows(query.Order("s.name ASC, s.id ASC"), emit)
}

func (r *repository) StreamExpenses(ctx context.Context, businessID uuid.UUID, filter ExpenseFilter, emit func(ExpenseRow) error) error {
	query := r.db.WithContext(ctx).Table("expenses e").
		Select("e.id, e.incurred_at, e.category, e.description, e.amount, e.created_at").
		Where("e.business_id = ? AND e.incurred_at BETWEEN ? AND ?", businessID, filter.From, filter.To)
	return streamRows(query.Order("e.incurred_at DESC, e.id DESC"), emit)
}

func streamRows[T any](query *gorm.DB, emit func(T) error) error {
	rows, err := query.Rows()
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var row T
		if err := query.ScanRows(rows, &row); err != nil {
			return err
		}
		if err := emit(row); err != nil {
			return err
		}
	}
	return rows.Err()
}

// escapeLike makes user input literal inside a LIKE pattern so "%" and "_"
// match themselves instead of acting as wildcards.
func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
