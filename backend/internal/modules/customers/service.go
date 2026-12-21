package customers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/businessos/backend/internal/shared/events"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrCustomerNotFound      = errors.New("customer not found")
	ErrCreditLimitExceeded   = errors.New("this would exceed the customer's credit limit")
	ErrInvalidPayment        = errors.New("payment amount must be positive")
	ErrPaymentExceedsBalance = errors.New("payment exceeds customer balance")
	ErrCreditExceedsBalance  = errors.New("credit note exceeds the customer's outstanding balance")
	ErrCreditHold            = errors.New("the customer is on credit hold")
	ErrAgingTotalOverflow    = errors.New("receivables aging total overflow")
)

type CreateInput struct {
	BusinessID      uuid.UUID
	Name            string
	Phone           string
	Email           string
	CreditLimit     int64
	CreditHold      bool
	RemindersOptOut bool
}

type UpdateInput struct {
	Name            *string
	Phone           *string
	Email           *string
	CreditLimit     *int64
	CreditHold      *bool
	RemindersOptOut *bool
}

type Service interface {
	Create(input CreateInput) (*Customer, error)
	Get(id, businessID uuid.UUID) (*Customer, error)
	List(businessID uuid.UUID) ([]Customer, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*Customer, error)
	ListAboveBalance(businessID uuid.UUID, threshold int64) ([]Customer, error)
	RecordPayment(id, businessID uuid.UUID, amount int64, note string) (*Customer, error)
	ListPayments(id, businessID uuid.UUID) ([]Payment, error)
	// FindOrCreateByPhone resolves a walk-in customer from the sales flow.
	FindOrCreateByPhone(businessID uuid.UUID, name, phone, email string) (*Customer, error)
	// ChargeCreditTx increases a customer's balance for a credit sale,
	// refusing if it would exceed their credit limit. Called from sales
	// inside the same transaction as the sale itself.
	ChargeCreditTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64, override bool) error
	// CreditAccountTx reduces a customer's balance for a refund/credit note,
	// refusing if it would go below zero. Called from sales inside the return
	// transaction so the refund and stock move atomically.
	CreditAccountTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error
	// GetAging reports open invoices bucketed by days past due.
	GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) (*AgingReport, error)
}

type service struct {
	repo      Repository
	publisher events.Publisher
}

func NewService(repo Repository, publishers ...events.Publisher) Service {
	return &service{repo: repo, publisher: events.First(publishers...)}
}

func (s *service) Create(input CreateInput) (*Customer, error) {
	c := &Customer{
		BusinessID:      input.BusinessID,
		Name:            input.Name,
		Phone:           input.Phone,
		Email:           input.Email,
		CreditLimit:     input.CreditLimit,
		CreditHold:      input.CreditHold,
		RemindersOptOut: input.RemindersOptOut,
	}
	if err := s.repo.Create(c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *service) Get(id, businessID uuid.UUID) (*Customer, error) {
	c, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrCustomerNotFound
	}
	return c, nil
}

func (s *service) List(businessID uuid.UUID) ([]Customer, error) {
	return s.repo.List(businessID)
}

// FindOrCreateByPhone resolves a walk-in customer captured at the point of
// sale. If a customer with the same phone already exists for the business it
// is reused; otherwise a new no-credit customer record is created so the
// business can follow up later.
func (s *service) FindOrCreateByPhone(businessID uuid.UUID, name, phone, email string) (*Customer, error) {
	if phone != "" {
		if existing, err := s.repo.FindByPhone(businessID, phone); err == nil {
			return existing, nil
		}
	}
	c := &Customer{
		BusinessID: businessID,
		Name:       name,
		Phone:      phone,
		Email:      email,
	}
	if err := s.repo.Create(c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*Customer, error) {
	c, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrCustomerNotFound
	}

	if input.Name != nil {
		c.Name = *input.Name
	}
	if input.Phone != nil {
		c.Phone = *input.Phone
	}
	if input.Email != nil {
		c.Email = *input.Email
	}
	if input.CreditLimit != nil {
		c.CreditLimit = *input.CreditLimit
	}
	if input.CreditHold != nil {
		c.CreditHold = *input.CreditHold
	}
	if input.RemindersOptOut != nil {
		c.RemindersOptOut = *input.RemindersOptOut
	}

	if err := s.repo.Update(c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *service) ListAboveBalance(businessID uuid.UUID, threshold int64) ([]Customer, error) {
	return s.repo.ListAboveBalance(businessID, threshold)
}

func (s *service) RecordPayment(id, businessID uuid.UUID, amount int64, note string) (*Customer, error) {
	if amount <= 0 {
		return nil, ErrInvalidPayment
	}
	c, err := s.repo.RecordPayment(id, businessID, &Payment{Amount: amount, Note: note})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrCustomerNotFound
	}
	if err != nil {
		return nil, err
	}
	if c != nil {
		events.PublishBestEffort(s.publisher, events.Event{
			BusinessID: businessID,
			Type:       events.TypePaymentRecorded,
			Data: map[string]any{
				"customer_id": id,
				"amount":      amount,
				"note":        note,
				"balance":     c.Balance,
			},
		})
	}
	return c, nil
}

func (s *service) ListPayments(id, businessID uuid.UUID) ([]Payment, error) {
	return s.repo.ListPayments(id, businessID)
}

func (s *service) ChargeCreditTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64, override bool) error {
	var c Customer
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND business_id = ?", customerID, businessID).First(&c).Error; err != nil {
		return ErrCustomerNotFound
	}

	if !override {
		if c.CreditHold {
			return ErrCreditHold
		}
		if !c.HasAvailableCredit(amount) {
			return ErrCreditLimitExceeded
		}
	}

	c.Balance += amount
	return tx.Save(&c).Error
}

// CreditAccountTx reduces a customer's balance for a refund, refusing if the
// balance would go below zero. The row is locked so concurrent returns cannot
// overdraw the account.
func (s *service) CreditAccountTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error {
	if amount <= 0 {
		return nil
	}
	var c Customer
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND business_id = ?", customerID, businessID).
		First(&c).Error; err != nil {
		return ErrCustomerNotFound
	}
	if c.Balance < amount {
		return ErrCreditExceedsBalance
	}
	c.Balance -= amount
	return tx.Save(&c).Error
}

// GetAging buckets open invoices by how far past due they are.
func (s *service) GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) (*AgingReport, error) {
	rows, err := s.repo.GetAging(ctx, businessID, asOf.UTC())
	if err != nil {
		return nil, err
	}
	report := &AgingReport{
		AsOf:       asOf.UTC(),
		Current:    []AgingCustomer{},
		Days1To30:  []AgingCustomer{},
		Days31To60: []AgingCustomer{},
		Days61To90: []AgingCustomer{},
		Days90Plus: []AgingCustomer{},
		Totals: map[AgingBucket]int64{
			AgingCurrent: 0, AgingDays1To30: 0, AgingDays31To60: 0, AgingDays61To90: 0, AgingDays90Plus: 0,
		},
	}
	for _, row := range rows {
		var bucket *[]AgingCustomer
		switch row.Bucket {
		case AgingCurrent:
			bucket = &report.Current
		case AgingDays1To30:
			bucket = &report.Days1To30
		case AgingDays31To60:
			bucket = &report.Days31To60
		case AgingDays61To90:
			bucket = &report.Days61To90
		case AgingDays90Plus:
			bucket = &report.Days90Plus
		default:
			return nil, fmt.Errorf("unknown customer aging bucket %q", row.Bucket)
		}
		if row.Remaining > 0 && row.Remaining > math.MaxInt64-report.Totals[row.Bucket] {
			return nil, ErrAgingTotalOverflow
		}
		*bucket = append(*bucket, row)
		report.Totals[row.Bucket] += row.Remaining
	}
	return report, nil
}
