package inventory

import (
	"time"

	"github.com/google/uuid"
)

type StockLevel struct {
	ID                uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID        uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	LocationID        uuid.UUID `gorm:"type:uuid;index;not null" json:"location_id"`
	ProductID         uuid.UUID `gorm:"type:uuid;index;not null" json:"product_id"`
	Quantity          int64     `gorm:"not null;default:0" json:"quantity"`
	LowStockThreshold int64     `gorm:"not null;default:200" json:"low_stock_threshold"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (StockLevel) TableName() string {
	return "stock_levels"
}

func (s StockLevel) IsLowStock() bool {
	return s.Quantity <= s.LowStockThreshold
}

type MovementType string

const (
	MovementRestock     MovementType = "restock"
	MovementSale        MovementType = "sale"
	MovementAdjustment  MovementType = "adjustment"
	MovementReturn      MovementType = "return"
	MovementTransferIn  MovementType = "transfer_in"
	MovementTransferOut MovementType = "transfer_out"
)

// MovementDirection lets an adjustment (or return) move stock either way.
// Restock is always incoming; sale and transfer_out are always outgoing.
type MovementDirection string

const (
	DirectionIn  MovementDirection = "in"
	DirectionOut MovementDirection = "out"
)

func SignedQuantity(t MovementType, direction MovementDirection, quantity int64) int64 {
	if quantity < 0 {
		quantity = -quantity
	}
	outgoing := t == MovementSale || t == MovementTransferOut ||
		((t == MovementAdjustment || t == MovementReturn) && direction == DirectionOut)
	if outgoing {
		return -quantity
	}
	return quantity
}

type StockMovement struct {
	ID         uuid.UUID    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID    `gorm:"type:uuid;index;not null" json:"business_id"`
	LocationID uuid.UUID    `gorm:"type:uuid;index;not null" json:"location_id"`
	ProductID  uuid.UUID    `gorm:"type:uuid;index;not null" json:"product_id"`
	TransferID *uuid.UUID   `gorm:"type:uuid;index" json:"transfer_id,omitempty"`
	Type       MovementType `gorm:"not null" json:"type"`
	Quantity   int64        `gorm:"not null" json:"quantity"` // signed: +in, -out
	Note       string       `json:"note,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
}

func (StockMovement) TableName() string {
	return "stock_movements"
}

type StockTransfer struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	FromLocationID uuid.UUID  `gorm:"type:uuid;index;not null" json:"from_location_id"`
	ToLocationID   uuid.UUID  `gorm:"type:uuid;index;not null" json:"to_location_id"`
	Note           string     `gorm:"not null;default:''" json:"note,omitempty"`
	CreatedBy      *uuid.UUID `gorm:"type:uuid" json:"created_by,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (StockTransfer) TableName() string { return "stock_transfers" }

type TransferItemInput struct {
	ProductID uuid.UUID
	Quantity  int64
}
type TransferInput struct {
	BusinessID     uuid.UUID
	FromLocationID uuid.UUID
	ToLocationID   uuid.UUID
	Note           string
	CreatedBy      *uuid.UUID
	Items          []TransferItemInput
}
