package sales

import (
	"time"

	"github.com/businessos/backend/internal/modules/invoices"
	"github.com/google/uuid"
)

type SaleType string

const (
	SaleTypeCash      SaleType = "cash"
	SaleTypeCredit    SaleType = "credit"
	SaleTypeQuotation SaleType = "quotation"
)

func (t SaleType) Valid() bool {
	return t == SaleTypeCash || t == SaleTypeCredit || t == SaleTypeQuotation
}

// QuotationStatus is the stored lifecycle of a quotation. Expiry is derived
// from ValidUntil at read time, so "expired" is never persisted.
type QuotationStatus string

const (
	QuotationDraft    QuotationStatus = "draft"
	QuotationSent     QuotationStatus = "sent"
	QuotationAccepted QuotationStatus = "accepted"
	QuotationExpired  QuotationStatus = "expired"
)

func (s QuotationStatus) Valid() bool {
	return s == QuotationDraft || s == QuotationSent || s == QuotationAccepted
}

type Sale struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	CustomerID  *uuid.UUID `gorm:"type:uuid;index" json:"customer_id,omitempty"` // nil = walk-in/cash sale
	SaleType    SaleType   `gorm:"not null;default:cash" json:"sale_type"`
	TotalAmount int64      `gorm:"not null" json:"total_amount"`       // cents, sum of line items
	Discount    int64      `gorm:"not null;default:0" json:"discount"` // cents
	Note        string     `json:"note,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`

	// Quotation lifecycle. Status/ValidUntil apply only to quotations; the
	// converted/source links connect a quotation to the sale it produced.
	Status            *QuotationStatus `gorm:"column:status" json:"status,omitempty"`
	ValidUntil        *time.Time       `gorm:"column:valid_until" json:"valid_until,omitempty"`
	ConvertedSaleID   *uuid.UUID       `gorm:"column:converted_sale_id" json:"converted_sale_id,omitempty"`
	SourceQuotationID *uuid.UUID       `gorm:"column:source_quotation_id" json:"source_quotation_id,omitempty"`

	// EffectiveStatus collapses stored status with expiry for display/filtering.
	EffectiveStatus string `gorm:"-" json:"effective_status,omitempty"`
	// CustomerName is filled on read for list/detail rendering.
	CustomerName string `gorm:"-" json:"customer_name,omitempty"`

	// InvoiceDueDate is supplied by the caller and only used to create the
	// matching invoice; it is not stored on the sale itself.
	InvoiceDueDate *time.Time `gorm:"-" json:"-"`
	// Invoice is the receivable document created with the sale, when the sale
	// is a completed cash or credit sale rather than a quotation.
	Invoice *invoices.Invoice `gorm:"-" json:"invoice,omitempty"`

	LineItems []SaleLineItem `gorm:"foreignKey:SaleID" json:"line_items,omitempty"`
}

func (Sale) TableName() string {
	return "sales"
}

// EffectiveStatusAt returns the stored quotation status, or "expired" when a
// draft/sent quotation is past its validity date. Non-quotations return "".
func (s *Sale) EffectiveStatusAt(now time.Time) string {
	if s.SaleType != SaleTypeQuotation {
		return ""
	}
	status := ""
	if s.Status != nil {
		status = string(*s.Status)
	}
	switch QuotationStatus(status) {
	case QuotationDraft, QuotationSent:
		if s.ValidUntil != nil && s.ValidUntil.Before(now) {
			return string(QuotationExpired)
		}
	case QuotationAccepted, QuotationExpired:
		// accepted is final; expired is already terminal.
	}
	return status
}

// applyEffectiveStatus fills the derived display field from the stored values.
func (s *Sale) applyEffectiveStatus(now time.Time) {
	s.EffectiveStatus = s.EffectiveStatusAt(now)
}

type SaleLineItem struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	SaleID      uuid.UUID `gorm:"type:uuid;index;not null" json:"sale_id"`
	ProductID   uuid.UUID `gorm:"type:uuid;index;not null" json:"product_id"`
	ProductName string    `gorm:"-" json:"product_name,omitempty"`
	Quantity    int64     `gorm:"not null" json:"quantity"`
	UnitPrice   int64     `gorm:"not null" json:"unit_price"`
	UnitCost    int64     `gorm:"not null;default:0" json:"unit_cost"`
	Subtotal    int64     `gorm:"not null" json:"subtotal"`
	CreatedAt   time.Time `json:"created_at"`
}

func (SaleLineItem) TableName() string {
	return "sale_line_items"
}
