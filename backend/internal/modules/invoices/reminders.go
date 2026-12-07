package invoices

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ReminderSender delivers a payment reminder (email today, SMS later).
type ReminderSender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// ReminderNotifier records an in-app notification for a sent reminder.
type ReminderNotifier interface {
	Notify(ctx context.Context, businessID, customerID, invoiceID uuid.UUID, invoiceNumber string, daysOverdue int) error
}

// ReminderGenerator sweeps overdue invoices and sends at most one reminder per
// invoice per cadence threshold.
type ReminderGenerator struct {
	db       *gorm.DB
	sender   ReminderSender
	notifier ReminderNotifier
	days     []int
}

func NewReminderGenerator(db *gorm.DB, sender ReminderSender, notifier ReminderNotifier, days []int) *ReminderGenerator {
	return &ReminderGenerator{db: db, sender: sender, notifier: notifier, days: days}
}

type overdueInvoice struct {
	ID            uuid.UUID
	InvoiceNumber string
	BusinessID    uuid.UUID
	CustomerID    uuid.UUID
	DueDate       time.Time
	Remaining     int64
	CustomerName  string
	CustomerEmail string
	BusinessName  string
}

func formatAmount(cents int64) string {
	return fmt.Sprintf("KSh %.2f", float64(cents)/100)
}

// reminderThreshold returns the highest cadence day that the invoice is at or
// past, or false when it is before the first threshold.
func reminderThreshold(days []int, daysOverdue int) (int, bool) {
	threshold := -1
	for _, d := range days {
		if d <= daysOverdue && d > threshold {
			threshold = d
		}
	}
	return threshold, threshold >= 0
}

// Run sends due reminders and returns how many were delivered.
func (g *ReminderGenerator) Run(ctx context.Context) (int, error) {
	var rows []overdueInvoice
	err := g.db.WithContext(ctx).Raw(`
		SELECT i.id, i.invoice_number, i.business_id, i.customer_id, i.due_date,
		       (i.total_amount - i.amount_paid) AS remaining,
		       c.name AS customer_name, c.email AS customer_email,
		       b.name AS business_name
		FROM invoices i
		JOIN customers c ON c.id = i.customer_id AND c.reminders_opt_out = FALSE
		JOIN businesses b ON b.id = i.business_id
		WHERE i.status <> 'paid' AND (i.total_amount - i.amount_paid) > 0
		  AND i.due_date < NOW()
	`).Scan(&rows).Error
	if err != nil {
		return 0, err
	}

	now := time.Now()
	sent := 0
	for _, inv := range rows {
		daysOverdue := int(now.Sub(inv.DueDate).Hours() / 24)
		if daysOverdue < 1 {
			continue
		}
		threshold, ok := reminderThreshold(g.days, daysOverdue)
		if !ok {
			continue
		}
		email := strings.TrimSpace(inv.CustomerEmail)
		if email == "" {
			continue
		}

		// Reserve the (invoice, threshold) slot so concurrent sweeps do not send
		// duplicates. The unique index enforces this atomically.
		res := g.db.WithContext(ctx).Exec(`
			INSERT INTO credit_reminders (business_id, customer_id, invoice_id, days_overdue, channel)
			VALUES (?, ?, ?, ?, 'email')
			ON CONFLICT (invoice_id, days_overdue) DO NOTHING
		`, inv.BusinessID, inv.CustomerID, inv.ID, threshold)
		if res.Error != nil {
			log.Printf("invoices: reminder reserve failed for %s: %v", inv.InvoiceNumber, res.Error)
			continue
		}
		if res.RowsAffected == 0 {
			continue
		}

		subject := fmt.Sprintf("Payment reminder: invoice %s is %d day(s) overdue", inv.InvoiceNumber, daysOverdue)
		body := fmt.Sprintf(
			"Hello %s,\n\nInvoice %s for %s was due on %s and remains unpaid.\n\n"+
				"Outstanding balance: %s\nDays overdue: %d\n\nPlease arrange payment, or contact %s if this is a mistake.\n",
			inv.CustomerName, inv.InvoiceNumber, formatAmount(inv.Remaining), inv.DueDate.Format("2006-01-02"),
			formatAmount(inv.Remaining), daysOverdue, inv.BusinessName,
		)
		if err := g.sender.Send(ctx, email, subject, body); err != nil {
			log.Printf("invoices: reminder send failed for %s: %v", inv.InvoiceNumber, err)
			// Release the slot so a later sweep can retry.
			_ = g.db.WithContext(ctx).Exec(
				`DELETE FROM credit_reminders WHERE invoice_id = ? AND days_overdue = ?`, inv.ID, threshold).Error
			continue
		}
		sent++

		if g.notifier != nil {
			if err := g.notifier.Notify(ctx, inv.BusinessID, inv.CustomerID, inv.ID, inv.InvoiceNumber, daysOverdue); err != nil {
				log.Printf("invoices: reminder notification failed for %s: %v", inv.InvoiceNumber, err)
			}
		}
	}
	return sent, nil
}

// StartReminderScheduler sweeps immediately and then every interval. It returns
// a stop function.
func StartReminderScheduler(db *gorm.DB, sender ReminderSender, notifier ReminderNotifier, days []int, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(context.Background())
	g := NewReminderGenerator(db, sender, notifier, days)

	run := func() {
		if n, err := g.Run(ctx); err != nil {
			log.Printf("invoices: reminder sweep failed: %v", err)
		} else if n > 0 {
			log.Printf("invoices: sent %d payment reminder(s)", n)
		}
	}

	go func() {
		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				run()
			case <-ctx.Done():
				return
			}
		}
	}()
	return cancel
}
