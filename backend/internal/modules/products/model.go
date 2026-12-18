package products

import (
	"time"

	"github.com/google/uuid"
)

type Product struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	Name       string    `gorm:"not null" json:"name"`
	Category   string    `json:"category"`
	Unit       string    `gorm:"not null" json:"unit"`
	Price      int64     `gorm:"not null" json:"price"`
	CostPrice  int64     `gorm:"not null;default:0" json:"cost_price"`
	SKU        string    `json:"sku,omitempty"`
	Barcode    string    `json:"barcode,omitempty"`
	// SupplierID is the preferred supplier used when auto-generating reorder
	// purchase orders. Products without one are not auto-reordered.
	SupplierID      *uuid.UUID `gorm:"type:uuid" json:"supplier_id,omitempty"`
	ReorderPoint    *int64     `json:"reorder_point,omitempty"`
	ReorderQuantity *int64     `json:"reorder_quantity,omitempty"`
	// TaxRateID selects the VAT rate. A nil value falls back to the business
	// default VAT rate at sale/purchase time.
	TaxRateID        *uuid.UUID `gorm:"type:uuid;index" json:"tax_rate_id,omitempty"`
	PriceIncludesTax bool       `gorm:"not null;default:false" json:"price_includes_tax"`

	// Derived fields filled on read so clients can render tax labels without a
	// second request.
	TaxName    string `gorm:"-" json:"tax_name,omitempty"`
	TaxRateBps int64  `gorm:"-" json:"tax_rate_bps"`
	TaxActive  bool   `gorm:"-" json:"tax_active"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Pricing is the narrow tax-aware view sales and purchases need.
type Pricing struct {
	Name             string
	Category         string
	Price            int64
	CostPrice        int64
	TaxRateID        *uuid.UUID
	TaxName          string
	TaxRateBps       int64
	PriceIncludesTax bool
}

func (Product) TableName() string {
	return "products"
}
