package suppliers

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Supplier struct {
	ID                 uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID         uuid.UUID      `gorm:"type:uuid;index;not null" json:"business_id"`
	Name               string         `gorm:"not null" json:"name"`
	Phone              string         `json:"phone"`
	Email              string         `json:"email,omitempty"`
	Address            string         `json:"address,omitempty"`
	OutstandingBalance int64          `gorm:"not null;default:0" json:"outstanding_balance"`
	PaymentTerms       string         `gorm:"not null;default:'net30'" json:"payment_terms"`
	DueDate            *time.Time     `gorm:"type:timestamptz" json:"due_date,omitempty"`
	LastReceivedAt     *time.Time     `gorm:"type:timestamptz" json:"last_received_at,omitempty"`
	QualityRating      *int           `gorm:"type:smallint" json:"quality_rating,omitempty"`
	QualityNote        string         `gorm:"not null;default:''" json:"quality_note,omitempty"`
	DeletedAt          gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

func (Supplier) TableName() string { return "suppliers" }

type Payment struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	SupplierID uuid.UUID `gorm:"type:uuid;index;not null" json:"supplier_id"`
	Amount     int64     `gorm:"not null" json:"amount"`
	Note       string    `json:"note,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Payment) TableName() string { return "supplier_payments" }

type AgingBucket string

const (
	AgingCurrent    AgingBucket = "current"
	AgingDays1To30  AgingBucket = "days_1_30"
	AgingDays31To60 AgingBucket = "days_31_60"
	AgingDays61To90 AgingBucket = "days_61_90"
	AgingDays90Plus AgingBucket = "days_90_plus"
)

type AgingSupplier struct {
	ID                 uuid.UUID   `json:"id"`
	Name               string      `json:"name"`
	OutstandingBalance int64       `json:"outstanding_balance"`
	DueDate            *time.Time  `json:"due_date"`
	DaysOverdue        int         `json:"days_overdue"`
	Bucket             AgingBucket `json:"-"`
}

// AgingReport ages current balances against each supplier's saved due date.
// AsOf is an aging reference, not a historical balance snapshot. Day boundaries
// are UTC; suppliers without a due date are included in Current.
type AgingReport struct {
	AsOf       time.Time             `json:"as_of"`
	Current    []AgingSupplier       `json:"current"`
	Days1To30  []AgingSupplier       `json:"days_1_30"`
	Days31To60 []AgingSupplier       `json:"days_31_60"`
	Days61To90 []AgingSupplier       `json:"days_61_90"`
	Days90Plus []AgingSupplier       `json:"days_90_plus"`
	Totals     map[AgingBucket]int64 `json:"totals"`
}

// ScorecardPeriod is the inclusive window used for every scorecard metric.
type ScorecardPeriod struct {
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Months int       `json:"months"`
}

type DeliveryScorecard struct {
	EvaluatedPurchases int64    `json:"evaluated_purchases"`
	OnTime             int64    `json:"on_time"`
	Late               int64    `json:"late"`
	OnTimeRate         *float64 `json:"on_time_rate"`
	AverageDaysLate    float64  `json:"average_days_late"`
	Pending            int64    `json:"pending"`
}

type PricePoint struct {
	PurchasedAt time.Time `json:"purchased_at"`
	UnitCost    int64     `json:"unit_cost"`
	Quantity    int64     `json:"quantity"`
}

type ProductPriceHistory struct {
	ProductID     uuid.UUID    `json:"product_id"`
	ProductName   string       `json:"product_name"`
	LastCost      int64        `json:"last_cost"`
	AverageCost   int64        `json:"average_cost"`
	MinCost       int64        `json:"min_cost"`
	MaxCost       int64        `json:"max_cost"`
	VariancePct   *float64     `json:"variance_pct"`
	RangePct      *float64     `json:"range_pct"`
	PurchaseCount int64        `json:"purchase_count"`
	Points        []PricePoint `json:"points"`
}

type PriceScorecard struct {
	StabilityScore *float64              `json:"stability_score"`
	Products       []ProductPriceHistory `json:"products"`
}

type QualityScorecard struct {
	ManualRating  *int     `json:"manual_rating"`
	ManualNote    string   `json:"manual_note"`
	OrderedUnits  int64    `json:"ordered_units"`
	RejectedUnits int64    `json:"rejected_units"`
	AccuracyRate  *float64 `json:"accuracy_rate"`
	Score         *float64 `json:"score"`
}

type ScoreTrend struct {
	Month         string   `json:"month"`
	Delivered     int64    `json:"delivered"`
	OnTime        int64    `json:"on_time"`
	OnTimeRate    *float64 `json:"on_time_rate"`
	OrderedUnits  int64    `json:"ordered_units"`
	RejectedUnits int64    `json:"rejected_units"`
	AccuracyRate  *float64 `json:"accuracy_rate"`
}

// SupplierScorecard combines delivery, price, and quality evidence for one
// supplier. Scores are percentages; nil means there was not enough data.
type SupplierScorecard struct {
	SupplierID   uuid.UUID         `json:"supplier_id"`
	SupplierName string            `json:"supplier_name"`
	Period       ScorecardPeriod   `json:"period"`
	OverallScore *float64          `json:"overall_score"`
	Grade        string            `json:"grade"`
	Delivery     DeliveryScorecard `json:"delivery"`
	Price        PriceScorecard    `json:"price"`
	Quality      QualityScorecard  `json:"quality"`
	Trends       []ScoreTrend      `json:"trends"`
}

// DeliveryMetrics is the raw delivery aggregate returned by the repository.
type DeliveryMetrics struct {
	Evaluated int64
	OnTime    int64
	Late      int64
	DaysLate  int64
	Pending   int64
}

// PriceLine is one received purchase line used to build price history.
type PriceLine struct {
	ProductID   uuid.UUID
	ProductName string
	UnitCost    int64
	Quantity    int64
	PurchasedAt time.Time
}

// QualityMetrics is the raw receipt accuracy aggregate.
type QualityMetrics struct {
	OrderedUnits  int64
	RejectedUnits int64
}

type DeliveryTrendRow struct {
	Month     time.Time
	Delivered int64
	OnTime    int64
}

type QualityTrendRow struct {
	Month         time.Time
	OrderedUnits  int64
	RejectedUnits int64
}

// ScorecardData is the repository snapshot consumed by the service.
type ScorecardData struct {
	Delivery       DeliveryMetrics
	PriceLines     []PriceLine
	Quality        QualityMetrics
	DeliveryTrends []DeliveryTrendRow
	QualityTrends  []QualityTrendRow
}
