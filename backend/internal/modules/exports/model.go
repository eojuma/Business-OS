package exports

import (
	"time"

	"github.com/google/uuid"
)

// ProductRow is one product row in the product CSV export.
type ProductRow struct {
	ID               uuid.UUID `gorm:"column:id"`
	Name             string    `gorm:"column:name"`
	Category         string    `gorm:"column:category"`
	Unit             string    `gorm:"column:unit"`
	Price            int64     `gorm:"column:price"`
	CostPrice        int64     `gorm:"column:cost_price"`
	SKU              string    `gorm:"column:sku"`
	Barcode          string    `gorm:"column:barcode"`
	SupplierName     string    `gorm:"column:supplier_name"`
	ReorderPoint     *int64    `gorm:"column:reorder_point"`
	ReorderQuantity  *int64    `gorm:"column:reorder_quantity"`
	TaxName          string    `gorm:"column:tax_name"`
	TaxRateBps       int64     `gorm:"column:tax_rate_bps"`
	PriceIncludesTax bool      `gorm:"column:price_includes_tax"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
}

// SaleRow is one sale row in the sales CSV export.
type SaleRow struct {
	ID                    uuid.UUID  `gorm:"column:id"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	SaleType              string     `gorm:"column:sale_type"`
	Status                string     `gorm:"column:status"`
	ValidUntil            *time.Time `gorm:"column:valid_until"`
	InvoiceNumber         string     `gorm:"column:invoice_number"`
	CustomerName          string     `gorm:"column:customer_name"`
	CustomerPhone         string     `gorm:"column:customer_phone"`
	LocationName          string     `gorm:"column:location_name"`
	TotalAmount           int64      `gorm:"column:total_amount"`
	TaxAmount             int64      `gorm:"column:tax_amount"`
	Discount              int64      `gorm:"column:discount"`
	PromoCode             string     `gorm:"column:promo_code"`
	RuleDiscount          int64      `gorm:"column:rule_discount"`
	PromoDiscount         int64      `gorm:"column:promo_discount"`
	LoyaltyDiscount       int64      `gorm:"column:loyalty_discount"`
	ManualDiscount        int64      `gorm:"column:manual_discount"`
	LoyaltyPointsRedeemed int64      `gorm:"column:loyalty_points_redeemed"`
	LoyaltyPointsEarned   int64      `gorm:"column:loyalty_points_earned"`
	Note                  string     `gorm:"column:note"`
}

// PurchaseRow is one purchase order row in the purchases CSV export.
type PurchaseRow struct {
	ID                   uuid.UUID  `gorm:"column:id"`
	PONumber             string     `gorm:"column:po_number"`
	CreatedAt            time.Time  `gorm:"column:created_at"`
	LocationName         string     `gorm:"column:location_name"`
	SupplierName         string     `gorm:"column:supplier_name"`
	Status               string     `gorm:"column:status"`
	Source               string     `gorm:"column:source"`
	TotalAmount          int64      `gorm:"column:total_amount"`
	TaxAmount            int64      `gorm:"column:tax_amount"`
	WithholdingTaxAmount int64      `gorm:"column:withholding_tax_amount"`
	AmountPaid           int64      `gorm:"column:amount_paid"`
	ExpectedAt           *time.Time `gorm:"column:expected_at"`
	DueDate              *time.Time `gorm:"column:due_date"`
	ReceivedAt           *time.Time `gorm:"column:received_at"`
	Note                 string     `gorm:"column:note"`
}

// CustomerRow is one customer row in the customers CSV export.
type CustomerRow struct {
	ID              uuid.UUID `gorm:"column:id"`
	Name            string    `gorm:"column:name"`
	Phone           string    `gorm:"column:phone"`
	Email           string    `gorm:"column:email"`
	Balance         int64     `gorm:"column:balance"`
	CreditLimit     int64     `gorm:"column:credit_limit"`
	CreditHold      bool      `gorm:"column:credit_hold"`
	RemindersOptOut bool      `gorm:"column:reminders_opt_out"`
	CreatedAt       time.Time `gorm:"column:created_at"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
}

// SupplierRow is one supplier row in the suppliers CSV export.
type SupplierRow struct {
	ID                 uuid.UUID  `gorm:"column:id"`
	Name               string     `gorm:"column:name"`
	Phone              string     `gorm:"column:phone"`
	Email              string     `gorm:"column:email"`
	Address            string     `gorm:"column:address"`
	OutstandingBalance int64      `gorm:"column:outstanding_balance"`
	PaymentTerms       string     `gorm:"column:payment_terms"`
	DueDate            *time.Time `gorm:"column:due_date"`
	LastReceivedAt     *time.Time `gorm:"column:last_received_at"`
	QualityRating      *int       `gorm:"column:quality_rating"`
	QualityNote        string     `gorm:"column:quality_note"`
	DeletedAt          *time.Time `gorm:"column:deleted_at"`
	CreatedAt          time.Time  `gorm:"column:created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at"`
}

// ExpenseRow is one expense row in the expenses CSV export.
type ExpenseRow struct {
	ID          uuid.UUID `gorm:"column:id"`
	IncurredAt  time.Time `gorm:"column:incurred_at"`
	Category    string    `gorm:"column:category"`
	Description string    `gorm:"column:description"`
	Amount      int64     `gorm:"column:amount"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}
