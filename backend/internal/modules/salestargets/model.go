package salestargets

import (
	"math"
	"time"

	"github.com/google/uuid"
)

// Target scopes supported by the sales-targets module.
const (
	ScopeBusiness = "business"
	ScopeProduct  = "product"
	ScopeCategory = "category"
)

// Progress status values returned to the frontend.
const (
	StatusInProgress       = "in_progress"
	StatusThresholdReached = "threshold_reached"
	StatusAchieved         = "achieved"
)

// Milestones recorded when an alert is generated.
const (
	MilestoneThreshold = "threshold"
	MilestoneAchieved  = "achieved"
)

// Target is one monthly sales target.
type Target struct {
	ID                    uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID            uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	Month                 time.Time  `gorm:"type:date;not null" json:"-"`
	Scope                 string     `gorm:"not null" json:"scope"`
	ProductID             *uuid.UUID `gorm:"type:uuid" json:"product_id,omitempty"`
	ProductName           string     `gorm:"column:product_name;->" json:"product_name,omitempty"`
	Category              string     `gorm:"not null;default:''" json:"category,omitempty"`
	TargetAmount          int64      `gorm:"not null" json:"target_amount"`
	AlertThresholdPercent int        `gorm:"not null;default:80" json:"alert_threshold_percent"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// TableName keeps GORM aligned with the migration.
func (Target) TableName() string { return "sales_targets" }

// Progress is the calculated attainment for one target.
type Progress struct {
	ActualAmount     int64
	RemainingAmount  int64
	ProgressPercent  float64
	ThresholdReached bool
	Achieved         bool
	Status           string
}

// CalculateProgress compares actual net revenue with a target. Threshold
// checks use integer cents so a boundary such as 80% is exact.
func CalculateProgress(targetAmount, actualAmount int64, thresholdPercent int) Progress {
	if targetAmount <= 0 {
		return Progress{ActualAmount: actualAmount, Status: StatusInProgress}
	}
	if thresholdPercent < 1 {
		thresholdPercent = 1
	}
	if thresholdPercent > 100 {
		thresholdPercent = 100
	}

	percent := math.Round(float64(actualAmount)/float64(targetAmount)*10000) / 100
	progress := Progress{
		ActualAmount:     actualAmount,
		ProgressPercent:  percent,
		ThresholdReached: actualAmount*100 >= targetAmount*int64(thresholdPercent),
		Achieved:         actualAmount >= targetAmount,
		Status:           StatusInProgress,
	}
	if progress.Achieved {
		progress.Status = StatusAchieved
	} else if progress.ThresholdReached {
		progress.Status = StatusThresholdReached
	}
	if actualAmount < targetAmount {
		progress.RemainingAmount = targetAmount - actualAmount
	}
	return progress
}

// TargetView is the API representation with progress attached.
type TargetView struct {
	ID                    uuid.UUID  `json:"id"`
	Month                 string     `json:"month"`
	Scope                 string     `json:"scope"`
	ProductID             *uuid.UUID `json:"product_id,omitempty"`
	ProductName           string     `json:"product_name,omitempty"`
	Category              string     `json:"category,omitempty"`
	TargetAmount          int64      `json:"target_amount"`
	AlertThresholdPercent int        `json:"alert_threshold_percent"`
	ActualAmount          int64      `json:"actual_amount"`
	RemainingAmount       int64      `json:"remaining_amount"`
	ProgressPercent       float64    `json:"progress_percent"`
	ThresholdReached      bool       `json:"threshold_reached"`
	Achieved              bool       `json:"achieved"`
	Status                string     `json:"status"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}
