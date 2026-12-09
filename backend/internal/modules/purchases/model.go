package purchases

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Purchase struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	LocationID uuid.UUID `gorm:"type:uuid;index;not null" json:"location_id"`
	// PONumber is assigned by the repository on create, e.g. PO-2026-0042.
	PONumber             string     `gorm:"not null" json:"po_number"`
	SupplierID           uuid.UUID  `gorm:"type:uuid;index;not null" json:"supplier_id"`
	Status               string     `gorm:"not null;default:'draft'" json:"status"`
	Source               string     `gorm:"not null;default:'manual'" json:"source"`
	TotalAmount          int64      `gorm:"not null" json:"total_amount"`
	TaxInclusive         bool       `gorm:"not null;default:false" json:"tax_inclusive"`
	TaxAmount            int64      `gorm:"not null;default:0" json:"tax_amount"`
	WithholdingRateBps   int64      `gorm:"not null;default:0" json:"withholding_rate_bps"`
	WithholdingTaxAmount int64      `gorm:"not null;default:0" json:"withholding_tax_amount"`
	AmountPaid           int64      `gorm:"not null;default:0" json:"amount_paid"`
	Note                 string     `json:"note,omitempty"`
	ReceivedAt           *time.Time `json:"received_at,omitempty"`
	DueDate              *time.Time `json:"due_date,omitempty"`
	ExpectedAt           *time.Time `json:"expected_at,omitempty"`
	// ReorderSnapshot captures the stock state that triggered an automated
	// reorder draft (source='reorder'); nil for manual purchases.
	ReorderSnapshot json.RawMessage    `gorm:"type:jsonb" json:"reorder_snapshot,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	Items           []PurchaseLineItem `gorm:"foreignKey:PurchaseID" json:"items,omitempty"`
}

func (Purchase) TableName() string { return "purchases" }

type PurchaseLineItem struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	PurchaseID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"purchase_id"`
	ProductID      uuid.UUID  `gorm:"type:uuid;index;not null" json:"product_id"`
	Quantity       int64      `gorm:"not null" json:"quantity"`
	ReceivedQty    int64      `gorm:"not null;default:0" json:"received_qty"`
	DiscrepancyQty int64      `gorm:"not null;default:0" json:"discrepancy_qty"`
	UnitCost       int64      `gorm:"not null" json:"unit_cost"`
	NetUnitCost    int64      `gorm:"not null;default:0" json:"net_unit_cost"`
	Subtotal       int64      `gorm:"not null" json:"subtotal"` // gross line total
	TaxRateID      *uuid.UUID `gorm:"type:uuid" json:"tax_rate_id,omitempty"`
	TaxName        string     `gorm:"not null;default:''" json:"tax_name,omitempty"`
	TaxRateBps     int64      `gorm:"not null;default:0" json:"tax_rate_bps"`
	TaxInclusive   bool       `gorm:"not null;default:false" json:"tax_inclusive"`
	NetAmount      int64      `gorm:"not null;default:0" json:"net_amount"`
	TaxAmount      int64      `gorm:"not null;default:0" json:"tax_amount"`
	// Note holds optional per-line delivery instructions, e.g. "fragile".
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func (PurchaseLineItem) TableName() string { return "purchase_line_items" }

// RemainingQty is the quantity still outstanding on the line item. Rejected
// units close the line without entering stock, so they reduce the remainder.
func (i PurchaseLineItem) RemainingQty() int64 {
	remaining := i.Quantity - i.ReceivedQty - i.DiscrepancyQty
	if remaining < 0 {
		return 0
	}
	return remaining
}

// FullyReceived reports whether the complete ordered quantity is accounted for
// by good or rejected units.
func (i PurchaseLineItem) FullyReceived() bool {
	return i.ReceivedQty >= i.Quantity || i.DiscrepancyQty >= i.Quantity-i.ReceivedQty
}

// FullyReceived reports whether every line item has been fully delivered.
func (p Purchase) FullyReceived() bool {
	if len(p.Items) == 0 {
		return false
	}
	for _, item := range p.Items {
		if !item.FullyReceived() {
			return false
		}
	}
	return true
}
