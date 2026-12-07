package customers

import (
	"errors"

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
)

type CreateInput struct {
	BusinessID  uuid.UUID
	Name        string
	Phone       string
	Email       string
	CreditLimit int64
}

type UpdateInput struct {
	Name        *string
	Phone       *string
	Email       *string
	CreditLimit *int64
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
	ChargeCreditTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error
	// CreditAccountTx reduces a customer's balance for a refund/credit note,
	// refusing if it would go below zero. Called from sales inside the return
	// transaction so the refund and stock move atomically.
	CreditAccountTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func (s *service) Create(input CreateInput) (*Customer, error) {
	c := &Customer{
		BusinessID:  input.BusinessID,
		Name:        input.Name,
		Phone:       input.Phone,
		Email:       input.Email,
		CreditLimit: input.CreditLimit,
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
	return c, err
}

func (s *service) ListPayments(id, businessID uuid.UUID) ([]Payment, error) {
	return s.repo.ListPayments(id, businessID)
}

func (s *service) ChargeCreditTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error {
	var c Customer
	if err := tx.Where("id = ? AND business_id = ?", customerID, businessID).First(&c).Error; err != nil {
		return ErrCustomerNotFound
	}

	if !c.HasAvailableCredit(amount) {
		return ErrCreditLimitExceeded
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
