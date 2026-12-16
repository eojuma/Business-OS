package search

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository reads matching rows for each allowed entity. Every query is
// scoped to one business so a caller can never page into another workspace.
type Repository interface {
	Search(ctx context.Context, businessID uuid.UUID, query string, types []EntityType, perTypeLimit int) ([]Candidate, error)
}

type repository struct {
	db *gorm.DB
}

// NewRepository creates a search repository.
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// Search collects up to perTypeLimit candidates for each requested entity. The
// service ranks the combined set, so repository ordering only needs to be
// deterministic.
func (r *repository) Search(ctx context.Context, businessID uuid.UUID, query string, types []EntityType, perTypeLimit int) ([]Candidate, error) {
	pattern := "%" + escapeLike(strings.ToLower(query)) + "%"
	candidates := make([]Candidate, 0, len(types)*perTypeLimit)

	for _, entity := range types {
		var (
			rows []Candidate
			err  error
		)
		switch entity {
		case EntityProduct:
			rows, err = r.searchProducts(ctx, businessID, pattern, perTypeLimit)
		case EntityCustomer:
			rows, err = r.searchCustomers(ctx, businessID, pattern, perTypeLimit)
		case EntitySupplier:
			rows, err = r.searchSuppliers(ctx, businessID, pattern, perTypeLimit)
		case EntitySale:
			rows, err = r.searchSales(ctx, businessID, pattern, perTypeLimit)
		case EntityPurchase:
			rows, err = r.searchPurchases(ctx, businessID, pattern, perTypeLimit)
		}
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, rows...)
	}

	return candidates, nil
}

func (r *repository) searchProducts(ctx context.Context, businessID uuid.UUID, pattern string, limit int) ([]Candidate, error) {
	var rows []struct {
		ID       uuid.UUID
		Name     string
		Category string
		SKU      string
		Barcode  string
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT id, name, COALESCE(category, '') AS category,
			COALESCE(sku, '') AS sku, COALESCE(barcode, '') AS barcode
		FROM products
		WHERE business_id = ?
			AND (LOWER(name) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(category, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(sku, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(barcode, '')) LIKE ? ESCAPE '\')
		ORDER BY name ASC, id ASC
		LIMIT ?`, businessID, pattern, pattern, pattern, pattern, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	candidates := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, Candidate{
			Type:      EntityProduct,
			ID:        row.ID,
			Title:     row.Name,
			Aliases:   compactAliases(row.Category, row.SKU, row.Barcode),
			Subtitle:  joinNonEmpty(" · ", row.Category, skuLabel(row.SKU)),
			Reference: row.SKU,
		})
	}
	return candidates, nil
}

func (r *repository) searchCustomers(ctx context.Context, businessID uuid.UUID, pattern string, limit int) ([]Candidate, error) {
	var rows []struct {
		ID    uuid.UUID
		Name  string
		Phone string
		Email string
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT id, name, COALESCE(phone, '') AS phone, COALESCE(email, '') AS email
		FROM customers
		WHERE business_id = ?
			AND (LOWER(name) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(phone, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(email, '')) LIKE ? ESCAPE '\')
		ORDER BY name ASC, id ASC
		LIMIT ?`, businessID, pattern, pattern, pattern, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	candidates := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, Candidate{
			Type:      EntityCustomer,
			ID:        row.ID,
			Title:     row.Name,
			Aliases:   compactAliases(row.Phone, row.Email),
			Subtitle:  joinNonEmpty(" · ", row.Phone, row.Email),
			Reference: firstNonEmpty(row.Phone, row.Email),
		})
	}
	return candidates, nil
}

func (r *repository) searchSuppliers(ctx context.Context, businessID uuid.UUID, pattern string, limit int) ([]Candidate, error) {
	var rows []struct {
		ID    uuid.UUID
		Name  string
		Phone string
		Email string
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT id, name, COALESCE(phone, '') AS phone, COALESCE(email, '') AS email
		FROM suppliers
		WHERE business_id = ? AND deleted_at IS NULL
			AND (LOWER(name) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(phone, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(email, '')) LIKE ? ESCAPE '\')
		ORDER BY name ASC, id ASC
		LIMIT ?`, businessID, pattern, pattern, pattern, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	candidates := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, Candidate{
			Type:      EntitySupplier,
			ID:        row.ID,
			Title:     row.Name,
			Aliases:   compactAliases(row.Phone, row.Email),
			Subtitle:  joinNonEmpty(" · ", row.Phone, row.Email),
			Reference: firstNonEmpty(row.Phone, row.Email),
		})
	}
	return candidates, nil
}

func (r *repository) searchSales(ctx context.Context, businessID uuid.UUID, pattern string, limit int) ([]Candidate, error) {
	var rows []struct {
		ID            uuid.UUID
		InvoiceNumber string
		CustomerName  string
		SaleType      string
		Status        string
		Note          string
		InvoiceID     *uuid.UUID
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT s.id,
			COALESCE(i.invoice_number, '') AS invoice_number,
			COALESCE(c.name, '') AS customer_name,
			s.sale_type,
			COALESCE(s.status, '') AS status,
			COALESCE(s.note, '') AS note,
			i.id AS invoice_id
		FROM sales s
		LEFT JOIN customers c ON c.id = s.customer_id
		LEFT JOIN invoices i ON i.sale_id = s.id
		WHERE s.business_id = ?
			AND (LOWER(COALESCE(i.invoice_number, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(c.name, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(s.note, '')) LIKE ? ESCAPE '\')
		ORDER BY s.created_at DESC, s.id ASC
		LIMIT ?`, businessID, pattern, pattern, pattern, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	candidates := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		title := row.InvoiceNumber
		if title == "" {
			title = saleTitle(row.SaleType, row.ID)
		}
		subtitle := joinNonEmpty(" · ", row.CustomerName, saleTypeLabel(row.SaleType), row.Status)
		candidates = append(candidates, Candidate{
			Type:     EntitySale,
			ID:       row.ID,
			Title:    title,
			Aliases:  compactAliases(row.InvoiceNumber, row.CustomerName, row.Note),
			Subtitle: subtitle,
			// Quotations have no invoice, so fall back to the customer name for
			// the deep link into the quotations list.
			Reference: firstNonEmpty(row.InvoiceNumber, row.CustomerName),
			InvoiceID: row.InvoiceID,
		})
	}
	return candidates, nil
}

func (r *repository) searchPurchases(ctx context.Context, businessID uuid.UUID, pattern string, limit int) ([]Candidate, error) {
	var rows []struct {
		ID           uuid.UUID
		PONumber     string
		SupplierName string
		Status       string
		Note         string
	}
	err := r.db.WithContext(ctx).Raw(`
		SELECT p.id, p.po_number,
			COALESCE(s.name, '') AS supplier_name,
			p.status,
			COALESCE(p.note, '') AS note
		FROM purchases p
		LEFT JOIN suppliers s ON s.id = p.supplier_id
		WHERE p.business_id = ?
			AND (LOWER(p.po_number) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(s.name, '')) LIKE ? ESCAPE '\'
				OR LOWER(COALESCE(p.note, '')) LIKE ? ESCAPE '\')
		ORDER BY p.created_at DESC, p.id ASC
		LIMIT ?`, businessID, pattern, pattern, pattern, limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	candidates := make([]Candidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, Candidate{
			Type:      EntityPurchase,
			ID:        row.ID,
			Title:     row.PONumber,
			Aliases:   compactAliases(row.PONumber, row.SupplierName, row.Note),
			Subtitle:  joinNonEmpty(" · ", row.SupplierName, row.Status),
			Reference: row.PONumber,
		})
	}
	return candidates, nil
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func compactAliases(values ...string) []string {
	aliases := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			aliases = append(aliases, value)
		}
	}
	return aliases
}

func joinNonEmpty(separator string, values ...string) string {
	parts := compactAliases(values...)
	return strings.Join(parts, separator)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func skuLabel(sku string) string {
	if sku == "" {
		return ""
	}
	return "SKU " + sku
}

func saleTypeLabel(saleType string) string {
	switch saleType {
	case "quotation":
		return "Quotation"
	case "credit":
		return "Credit sale"
	default:
		return "Cash sale"
	}
}

func saleTitle(saleType string, id uuid.UUID) string {
	short := id.String()
	if len(short) > 8 {
		short = short[:8]
	}
	switch saleType {
	case "quotation":
		return "Quotation " + short
	default:
		return "Sale " + short
	}
}
