package pricing

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// OptionalTime distinguishes an omitted JSON field from an explicit null. It
// lets PATCH requests clear a promo window while leaving it untouched otherwise.
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

func (o *OptionalTime) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if strings.TrimSpace(raw) == "" {
		o.Value = nil
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return fmt.Errorf("invalid timestamp %q", raw)
	}
	o.Value = &parsed
	return nil
}

// Scope identifies what a volume discount rule applies to.
type Scope string

const (
	ScopeAll      Scope = "all"
	ScopeProduct  Scope = "product"
	ScopeCategory Scope = "category"
)

func (s Scope) Valid() bool {
	return s == ScopeAll || s == ScopeProduct || s == ScopeCategory
}

// DiscountType selects a percentage (basis points) or fixed cent amount.
type DiscountType string

const (
	DiscountPercent DiscountType = "percent"
	DiscountFixed   DiscountType = "fixed"
)

func (t DiscountType) Valid() bool {
	return t == DiscountPercent || t == DiscountFixed
}

// Rule is a volume discount. Tiers are expressed as several rules for the same
// target with increasing MinQuantity.
type Rule struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID   uuid.UUID    `gorm:"type:uuid;index;not null" json:"business_id"`
	Name         string       `gorm:"not null" json:"name"`
	Scope        Scope        `gorm:"not null" json:"scope"`
	ProductID    *uuid.UUID   `gorm:"type:uuid" json:"product_id,omitempty"`
	Category     string       `json:"category,omitempty"`
	MinQuantity  int64        `gorm:"not null;default:1" json:"min_quantity"`
	DiscountType DiscountType `gorm:"not null" json:"discount_type"`
	Value        int64        `gorm:"not null" json:"value"`
	Priority     int          `gorm:"not null;default:0" json:"priority"`
	Active       bool         `gorm:"not null;default:true" json:"active"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

func (Rule) TableName() string { return "discount_rules" }

// PromoCode is a manually entered code with a validity window and usage cap.
type PromoCode struct {
	ID           uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID   uuid.UUID    `gorm:"type:uuid;index;not null" json:"business_id"`
	Code         string       `gorm:"not null" json:"code"`
	Description  string       `gorm:"not null;default:''" json:"description"`
	DiscountType DiscountType `gorm:"not null" json:"discount_type"`
	Value        int64        `gorm:"not null" json:"value"`
	MinSubtotal  int64        `gorm:"not null;default:0" json:"min_subtotal"`
	StartsAt     *time.Time   `json:"starts_at,omitempty"`
	EndsAt       *time.Time   `json:"ends_at,omitempty"`
	MaxUses      int64        `gorm:"not null;default:0" json:"max_uses"`
	UsedCount    int64        `gorm:"not null;default:0" json:"used_count"`
	Active       bool         `gorm:"not null;default:true" json:"active"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

func (PromoCode) TableName() string { return "promo_codes" }

// LoyaltySettings configures earning and redemption for one business. Absent
// rows behave as disabled defaults.
type LoyaltySettings struct {
	BusinessID       uuid.UUID `gorm:"type:uuid;primaryKey" json:"business_id"`
	Enabled          bool      `gorm:"not null;default:false" json:"enabled"`
	EarnPointsPer100 int64     `gorm:"column:earn_points_per_100;not null;default:1" json:"earn_points_per_100"`
	PointValueCents  int64     `gorm:"not null;default:100" json:"point_value_cents"`
	MinRedeemPoints  int64     `gorm:"not null;default:100" json:"min_redeem_points"`
	MaxRedeemPercent int64     `gorm:"not null;default:50" json:"max_redeem_percent"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (LoyaltySettings) TableName() string { return "loyalty_settings" }

// DefaultLoyaltySettings is returned when a business has never saved settings.
func DefaultLoyaltySettings(businessID uuid.UUID) LoyaltySettings {
	return LoyaltySettings{
		BusinessID:       businessID,
		Enabled:          false,
		EarnPointsPer100: 1,
		PointValueCents:  100,
		MinRedeemPoints:  100,
		MaxRedeemPercent: 50,
	}
}

// LoyaltyAccount is the running point balance for a customer.
type LoyaltyAccount struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID    uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	CustomerID    uuid.UUID `gorm:"type:uuid;index;not null" json:"customer_id"`
	PointsBalance int64     `gorm:"not null;default:0" json:"points_balance"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (LoyaltyAccount) TableName() string { return "loyalty_accounts" }

// LoyaltyTransaction is an append-only ledger row. Points are signed: positive
// for earn/adjust-up, negative for redeem/adjust-down/return.
type LoyaltyTransaction struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	CustomerID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"customer_id"`
	SaleID       *uuid.UUID `gorm:"type:uuid" json:"sale_id,omitempty"`
	Kind         string     `gorm:"not null" json:"kind"`
	Points       int64      `gorm:"not null" json:"points"`
	BalanceAfter int64      `gorm:"not null" json:"balance_after"`
	Note         string     `gorm:"not null;default:''" json:"note"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (LoyaltyTransaction) TableName() string { return "loyalty_transactions" }

// LineInput is one priced sale line passed to the engine.
type LineInput struct {
	ProductID uuid.UUID
	Category  string
	Quantity  int64
	UnitPrice int64
	Gross     int64
}

// QuoteInput describes the document being priced.
type QuoteInput struct {
	BusinessID     uuid.UUID
	CustomerID     *uuid.UUID
	Lines          []LineInput
	SaleType       string
	ManualDiscount int64
	PromoCode      string
	LoyaltyPoints  int64
	Now            time.Time
}

// Context carries the business configuration loaded for a quote.
type Context struct {
	Rules         []Rule
	Promo         *PromoCode
	Loyalty       LoyaltySettings
	PointsBalance int64
}

// LineQuote is the priced result for one line.
type LineQuote struct {
	ProductID uuid.UUID  `json:"product_id"`
	Quantity  int64      `json:"quantity"`
	UnitPrice int64      `json:"unit_price"`
	Subtotal  int64      `json:"subtotal"`
	Discount  int64      `json:"discount"`
	RuleID    *uuid.UUID `json:"rule_id,omitempty"`
	RuleName  string     `json:"rule_name,omitempty"`
	Total     int64      `json:"total"`
}

// Quote is a fully priced document. Messages lists every validation problem;
// callers reject the sale when it is non-empty.
type Quote struct {
	Subtotal               int64       `json:"subtotal"`
	TaxAmount              int64       `json:"tax_amount"`
	RuleDiscount           int64       `json:"rule_discount"`
	PromoDiscount          int64       `json:"promo_discount"`
	LoyaltyDiscount        int64       `json:"loyalty_discount"`
	ManualDiscount         int64       `json:"manual_discount"`
	Discount               int64       `json:"discount"`
	Total                  int64       `json:"total"`
	PromoCode              string      `json:"promo_code,omitempty"`
	PromoID                *uuid.UUID  `json:"-"`
	PromoValid             bool        `json:"promo_valid"`
	LoyaltyEnabled         bool        `json:"loyalty_enabled"`
	LoyaltyAvailablePoints int64       `json:"loyalty_available_points"`
	LoyaltyPointValueCents int64       `json:"loyalty_point_value_cents"`
	LoyaltyMinRedeemPoints int64       `json:"loyalty_min_redeem_points"`
	LoyaltyPointsRedeemed  int64       `json:"loyalty_points_redeemed"`
	LoyaltyPointsEarned    int64       `json:"loyalty_points_earned"`
	Messages               []string    `json:"messages"`
	Lines                  []LineQuote `json:"lines"`
}

// Valid reports whether the quote can be committed.
func (q Quote) Valid() bool { return len(q.Messages) == 0 }

// CompletedSale reports whether the sale type moves money and stock. Quotations
// only carry volume and manual discounts.
func CompletedSale(saleType string) bool {
	switch strings.ToLower(strings.TrimSpace(saleType)) {
	case "", "cash", "credit":
		return true
	default:
		return false
	}
}

// NormalizeCode trims and upper-cases a promo code for comparison and storage.
func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
