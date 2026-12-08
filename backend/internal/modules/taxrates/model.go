package taxrates

import (
	"time"

	"github.com/google/uuid"
)

// Kind separates VAT rates from withholding rates. Only VAT rates are linked
// to products; withholding rates are applied to received purchases.
type Kind string

const (
	KindVAT         Kind = "vat"
	KindWithholding Kind = "withholding"
)

func (k Kind) Valid() bool { return k == KindVAT || k == KindWithholding }

type TaxRate struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	Name       string    `gorm:"not null" json:"name"`
	Kind       Kind      `gorm:"not null;default:vat" json:"kind"`
	// RateBps is the rate in basis points. 16% is stored as 1600.
	RateBps   int64     `gorm:"not null" json:"rate_bps"`
	IsDefault bool      `gorm:"not null;default:false" json:"is_default"`
	Active    bool      `gorm:"not null;default:true" json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (TaxRate) TableName() string { return "tax_rates" }
