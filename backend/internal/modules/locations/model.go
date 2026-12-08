package locations

import (
	"time"

	"github.com/google/uuid"
)

type Location struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	Name       string    `gorm:"not null" json:"name"`
	Code       string    `gorm:"not null;default:''" json:"code,omitempty"`
	Address    string    `gorm:"not null;default:''" json:"address,omitempty"`
	Active     bool      `gorm:"not null;default:true" json:"active"`
	IsDefault  bool      `gorm:"not null;default:false" json:"is_default"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Location) TableName() string { return "locations" }
