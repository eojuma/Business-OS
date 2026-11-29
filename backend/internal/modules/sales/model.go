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

type Sale struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID  uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	CustomerID  *uuid.UUID `gorm:"type:uuid;index" json:"customer_id,omitempty"` // nil = walk-in/cash sale
	SaleType    SaleType   `gorm:"not null;default:cash" json:"sale_type"`
	TotalAmount int64      `gorm:"not null" json:"total_amount"`       // cents, sum of line items
	Discount    int64      `gorm:"not null;default:0" json:"discount"` // cents
	Note        string     `json:"note,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`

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
