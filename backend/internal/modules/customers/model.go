package customers

import (
	"time"

	"github.com/google/uuid"
)

type Customer struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID  uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	Name        string    `gorm:"not null" json:"name"`
	Phone       string    `json:"phone"`
	Email       string    `json:"email,omitempty"`
	Balance     int64     `gorm:"not null;default:0" json:"balance"`      // cents, amount currently owed
	CreditLimit int64     `gorm:"not null;default:0" json:"credit_limit"` // cents, 0 = no credit allowed
	// CreditHold blocks new credit sales unless an explicit override is used.
	CreditHold bool `gorm:"not null;default:false" json:"credit_hold"`
	// RemindersOptOut suppresses automated payment reminders for the customer.
	RemindersOptOut bool      `gorm:"not null;default:false" json:"reminders_opt_out"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (Customer) TableName() string {
	return "customers"
}

func (c Customer) HasAvailableCredit(amount int64) bool {
	return c.Balance+amount <= c.CreditLimit
}

type Payment struct {
	ID         uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID `gorm:"type:uuid;index;not null" json:"business_id"`
	CustomerID uuid.UUID `gorm:"type:uuid;index;not null" json:"customer_id"`
	Amount     int64     `gorm:"not null;check:amount > 0" json:"amount"`
	Note       string    `json:"note,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Payment) TableName() string { return "customer_payments" }

// AgingBucket categorises a receivable by how long it is past due.
type AgingBucket string

const (
	AgingCurrent    AgingBucket = "current"
	AgingDays1To30  AgingBucket = "days_1_30"
	AgingDays31To60 AgingBucket = "days_31_60"
	AgingDays61To90 AgingBucket = "days_61_90"
	AgingDays90Plus AgingBucket = "days_90_plus"
)

// AgingCustomer is one open invoice aged against its due date.
type AgingCustomer struct {
	InvoiceID    uuid.UUID   `json:"invoice_id"`
	CustomerID   uuid.UUID   `json:"customer_id"`
	CustomerName string      `json:"customer_name"`
	Remaining    int64       `json:"remaining"`
	DueDate      time.Time   `json:"due_date"`
	DaysOverdue  int         `json:"days_overdue"`
	Bucket       AgingBucket `json:"-"`
}

// AgingReport is the receivable aging grouped into the standard buckets.
type AgingReport struct {
	AsOf       time.Time             `json:"as_of"`
	Current    []AgingCustomer       `json:"current"`
	Days1To30  []AgingCustomer       `json:"days_1_30"`
	Days31To60 []AgingCustomer       `json:"days_31_60"`
	Days61To90 []AgingCustomer       `json:"days_61_90"`
	Days90Plus []AgingCustomer       `json:"days_90_plus"`
	Totals     map[AgingBucket]int64 `json:"totals"`
}
