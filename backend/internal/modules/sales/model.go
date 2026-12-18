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
	ID                    uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID            uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	CustomerID            *uuid.UUID `gorm:"type:uuid;index" json:"customer_id,omitempty"` // nil = walk-in/cash sale
	LocationID            uuid.UUID  `gorm:"type:uuid;index;not null" json:"location_id"`
	SaleType              SaleType   `gorm:"not null;default:cash" json:"sale_type"`
	TotalAmount           int64      `gorm:"not null" json:"total_amount"`                    // cents, gross total after discount
	TaxAmount             int64      `gorm:"not null;default:0" json:"tax_amount"`            // cents, output tax in the gross total
	Discount              int64      `gorm:"not null;default:0" json:"discount"`              // cents, sum of discount components
	PromoCode             string     `gorm:"not null;default:''" json:"promo_code,omitempty"` // applied promo code
	RuleDiscount          int64      `gorm:"not null;default:0" json:"rule_discount"`         // cents, volume rules
	PromoDiscount         int64      `gorm:"not null;default:0" json:"promo_discount"`        // cents, promo code
	LoyaltyDiscount       int64      `gorm:"not null;default:0" json:"loyalty_discount"`      // cents, points redeemed
	ManualDiscount        int64      `gorm:"not null;default:0" json:"manual_discount"`       // cents, cashier discount
	LoyaltyPointsRedeemed int64      `gorm:"not null;default:0" json:"loyalty_points_redeemed"`
	LoyaltyPointsEarned   int64      `gorm:"not null;default:0" json:"loyalty_points_earned"`
	Note                  string     `json:"note,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`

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
	// AllowCreditOverride lets a credit sale bypass the customer's limit/hold.
	AllowCreditOverride bool `gorm:"-" json:"-"`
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
	ID               uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	SaleID           uuid.UUID  `gorm:"type:uuid;index;not null" json:"sale_id"`
	ProductID        uuid.UUID  `gorm:"type:uuid;index;not null" json:"product_id"`
	ProductName      string     `gorm:"-" json:"product_name,omitempty"`
	Quantity         int64      `gorm:"not null" json:"quantity"`
	ReturnedQty      int64      `gorm:"not null;default:0" json:"returned_qty"`
	UnitPrice        int64      `gorm:"not null" json:"unit_price"`
	UnitCost         int64      `gorm:"not null;default:0" json:"unit_cost"`
	Subtotal         int64      `gorm:"not null" json:"subtotal"` // gross line total
	DiscountAmount   int64      `gorm:"not null;default:0" json:"discount_amount"`
	DiscountRuleID   *uuid.UUID `gorm:"type:uuid" json:"discount_rule_id,omitempty"`
	DiscountRuleName string     `gorm:"not null;default:''" json:"discount_rule_name,omitempty"`
	TaxRateID        *uuid.UUID `gorm:"type:uuid" json:"tax_rate_id,omitempty"`
	TaxName          string     `gorm:"not null;default:''" json:"tax_name,omitempty"`
	TaxRateBps       int64      `gorm:"not null;default:0" json:"tax_rate_bps"`
	TaxInclusive     bool       `gorm:"not null;default:false" json:"tax_inclusive"`
	NetAmount        int64      `gorm:"not null;default:0" json:"net_amount"`
	TaxAmount        int64      `gorm:"not null;default:0" json:"tax_amount"`
	CreatedAt        time.Time  `json:"created_at"`
}

func (SaleLineItem) TableName() string {
	return "sale_line_items"
}

// RemainingReturnable is the quantity still available to return on this line.
func (i SaleLineItem) RemainingReturnable() int64 {
	remaining := i.Quantity - i.ReturnedQty
	if remaining < 0 {
		return 0
	}
	return remaining
}

// RefundMethod records how a customer return was settled.
type RefundMethod string

const (
	RefundCash       RefundMethod = "cash"
	RefundCreditNote RefundMethod = "credit_note"
)

func (m RefundMethod) Valid() bool {
	return m == RefundCash || m == RefundCreditNote
}

// Return is a completed customer return against a sale.
type Return struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID   uuid.UUID    `gorm:"type:uuid;index;not null" json:"business_id"`
	SaleID       uuid.UUID    `gorm:"type:uuid;index;not null" json:"sale_id"`
	LocationID   uuid.UUID    `gorm:"type:uuid;index;not null" json:"location_id"`
	Status       string       `gorm:"not null;default:'completed'" json:"status"`
	RefundMethod RefundMethod `gorm:"not null" json:"refund_method"`
	RefundAmount int64        `gorm:"not null" json:"refund_amount"`
	TaxAmount    int64        `gorm:"not null;default:0" json:"tax_amount"`
	CostAmount   int64        `gorm:"not null;default:0" json:"cost_amount"`
	Restock      bool         `gorm:"not null;default:true" json:"restock"`
	Note         string       `json:"note,omitempty"`
	CreatedAt    time.Time    `json:"created_at"`

	Items []ReturnItem `gorm:"foreignKey:ReturnID" json:"items,omitempty"`
}

func (Return) TableName() string { return "sale_returns" }

// ReturnItem is one returned line, tied back to the original sale line.
type ReturnItem struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ReturnID       uuid.UUID  `gorm:"type:uuid;index;not null" json:"return_id"`
	SaleLineItemID uuid.UUID  `gorm:"type:uuid;not null" json:"sale_line_item_id"`
	ProductID      uuid.UUID  `gorm:"type:uuid;index;not null" json:"product_id"`
	ProductName    string     `gorm:"-" json:"product_name,omitempty"`
	Quantity       int64      `gorm:"not null" json:"quantity"`
	UnitPrice      int64      `gorm:"not null" json:"unit_price"`
	UnitCost       int64      `gorm:"not null;default:0" json:"unit_cost"`
	Subtotal       int64      `gorm:"not null" json:"subtotal"`
	NetAmount      int64      `gorm:"not null" json:"net_amount"`
	TaxRateID      *uuid.UUID `gorm:"type:uuid" json:"tax_rate_id,omitempty"`
	TaxName        string     `gorm:"not null;default:''" json:"tax_name,omitempty"`
	TaxRateBps     int64      `gorm:"not null;default:0" json:"tax_rate_bps"`
	TaxInclusive   bool       `gorm:"not null;default:false" json:"tax_inclusive"`
	TaxAmount      int64      `gorm:"not null;default:0" json:"tax_amount"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (ReturnItem) TableName() string { return "sale_return_items" }
