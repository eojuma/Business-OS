package customers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository interface {
	Create(c *Customer) error
	FindByID(id, businessID uuid.UUID) (*Customer, error)
	FindByPhone(businessID uuid.UUID, phone string) (*Customer, error)
	List(businessID uuid.UUID) ([]Customer, error)
	Update(c *Customer) error
	ListAboveBalance(businessID uuid.UUID, threshold int64) ([]Customer, error)
	RecordPayment(id, businessID uuid.UUID, payment *Payment) (*Customer, error)
	ListPayments(id, businessID uuid.UUID) ([]Payment, error)
	GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) ([]AgingCustomer, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(c *Customer) error {
	return r.db.Create(c).Error
}

func (r *repository) FindByID(id, businessID uuid.UUID) (*Customer, error) {
	var c Customer
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&c).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repository) FindByPhone(businessID uuid.UUID, phone string) (*Customer, error) {
	var c Customer
	if err := r.db.Where("business_id = ? AND phone = ?", businessID, phone).First(&c).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repository) List(businessID uuid.UUID) ([]Customer, error) {
	var customers []Customer
	if err := r.db.Where("business_id = ?", businessID).Order("name asc").Find(&customers).Error; err != nil {
		return nil, err
	}
	return customers, nil
}

func (r *repository) Update(c *Customer) error {
	return r.db.Save(c).Error
}

func (r *repository) ListAboveBalance(businessID uuid.UUID, threshold int64) ([]Customer, error) {
	var customers []Customer
	err := r.db.Where("business_id = ? AND balance > ?", businessID, threshold).
		Order("balance desc").Find(&customers).Error
	if err != nil {
		return nil, err
	}
	return customers, nil
}

// RecordPayment applies a customer payment FIFO across their open invoices,
// keeping invoice balances and the customer balance in sync, then records the
// customer-level payment row.
func (r *repository) RecordPayment(id, businessID uuid.UUID, payment *Payment) (*Customer, error) {
	var customer Customer
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND business_id = ?", id, businessID).First(&customer).Error; err != nil {
			return err
		}
		if payment.Amount > customer.Balance {
			return ErrPaymentExceedsBalance
		}

		// Lock the open invoices oldest-due first so allocations are stable.
		var open []struct {
			ID          uuid.UUID
			TotalAmount int64
			AmountPaid  int64
		}
		if err := tx.Raw(`
			SELECT id, total_amount, amount_paid
			FROM invoices
			WHERE business_id = ? AND customer_id = ? AND status <> 'paid'
			  AND (total_amount - amount_paid) > 0
			ORDER BY due_date ASC, created_at ASC, id ASC
			FOR UPDATE
		`, businessID, id).Scan(&open).Error; err != nil {
			return err
		}

		remaining := payment.Amount
		for _, invoice := range open {
			if remaining <= 0 {
				break
			}
			available := invoice.TotalAmount - invoice.AmountPaid
			if available <= 0 {
				continue
			}
			alloc := remaining
			if alloc > available {
				alloc = available
			}
			if err := tx.Exec(`
				INSERT INTO invoice_payments (business_id, invoice_id, amount, note, paid_at)
				VALUES (?, ?, ?, ?, NOW())
			`, businessID, invoice.ID, alloc, "customer payment").Error; err != nil {
				return err
			}
			paid := invoice.AmountPaid + alloc
			status := "unpaid"
			switch {
			case paid >= invoice.TotalAmount:
				status = "paid"
			case paid > 0:
				status = "partial"
			}
			if err := tx.Exec(`
				UPDATE invoices SET amount_paid = ?, status = ?, updated_at = NOW()
				WHERE id = ? AND business_id = ?
			`, paid, status, invoice.ID, businessID).Error; err != nil {
				return err
			}
			remaining -= alloc
		}

		res := tx.Exec(`
			UPDATE customers SET balance = balance - ?, updated_at = NOW()
			WHERE id = ? AND business_id = ? AND balance >= ?
		`, payment.Amount, id, businessID, payment.Amount)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrPaymentExceedsBalance
		}
		customer.Balance -= payment.Amount

		payment.BusinessID, payment.CustomerID = businessID, id
		return tx.Create(payment).Error
	})
	return &customer, err
}

func (r *repository) ListPayments(id, businessID uuid.UUID) ([]Payment, error) {
	var payments []Payment
	err := r.db.Where("customer_id = ? AND business_id = ?", id, businessID).Order("created_at desc").Find(&payments).Error
	return payments, err
}

// GetAging ages open invoices against their due dates, per invoice, mirroring
// the supplier aging report. Explicit UTC date arithmetic keeps day boundaries
// independent of the connection's time zone.
func (r *repository) GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) ([]AgingCustomer, error) {
	var rows []AgingCustomer
	err := r.db.WithContext(ctx).Raw(`
		SELECT invoice_id, customer_id, customer_name, remaining, due_date, days_overdue,
			CASE
				WHEN days_overdue = 0 THEN 'current'
				WHEN days_overdue <= 30 THEN 'days_1_30'
				WHEN days_overdue <= 60 THEN 'days_31_60'
				WHEN days_overdue <= 90 THEN 'days_61_90'
				ELSE 'days_90_plus'
			END AS bucket
		FROM (
			SELECT i.id AS invoice_id, i.customer_id, c.name AS customer_name,
			       (i.total_amount - i.amount_paid) AS remaining, i.due_date,
			       GREATEST(0, (?::timestamptz AT TIME ZONE 'UTC')::date
			           - (i.due_date AT TIME ZONE 'UTC')::date) AS days_overdue
			FROM invoices i
			JOIN customers c ON c.id = i.customer_id
			WHERE i.business_id = ? AND i.status <> 'paid'
			  AND (i.total_amount - i.amount_paid) > 0
		) AS aged
		ORDER BY customer_name, due_date, invoice_id
	`, asOf.UTC(), businessID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}
