package invoices

import (
	"context"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/customers"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type fakeReminderSender struct{ sent []string }

func (f *fakeReminderSender) Send(_ context.Context, to, _, _ string) error {
	f.sent = append(f.sent, to)
	return nil
}

type fakeReminderNotifier struct{ calls int }

func (f *fakeReminderNotifier) Notify(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string, int) error {
	f.calls++
	return nil
}

func TestReminderThreshold(t *testing.T) {
	days := []int{1, 7, 14, 30}
	cases := []struct {
		overdue int
		want    int
		ok      bool
	}{
		{0, -1, false},
		{3, 1, true},
		{7, 7, true},
		{10, 7, true},
		{45, 30, true},
	}
	for _, tc := range cases {
		got, ok := reminderThreshold(days, tc.overdue)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("reminderThreshold(%d) = (%d,%t), want (%d,%t)", tc.overdue, got, ok, tc.want, tc.ok)
		}
	}
}

func TestReminderGeneratorSendsOncePerThreshold(t *testing.T) {
	db, businessID := setupInvoicesTestDB(t)
	customerID := seedCustomer(t, db, businessID, 1000)
	if err := db.Model(&customers.Customer{}).Where("id = ?", customerID).
		Update("email", "customer@example.com").Error; err != nil {
		t.Fatalf("set customer email: %v", err)
	}
	now := time.Now()
	seedSale(t, db, businessID, customerID, "credit", 1000, 0, now.AddDate(0, 0, -10), now.AddDate(0, 0, -10))

	sender := &fakeReminderSender{}
	notifier := &fakeReminderNotifier{}
	gen := NewReminderGenerator(db, sender, notifier, []int{1, 7, 14, 30})

	sent, err := gen.Run(context.Background())
	if err != nil {
		t.Fatalf("run reminders: %v", err)
	}
	if sent != 1 || len(sender.sent) != 1 || notifier.calls != 1 {
		t.Fatalf("sent=%d emails=%d notifications=%d, want 1 each", sent, len(sender.sent), notifier.calls)
	}

	var recorded int64
	if err := db.Table("credit_reminders").Where("business_id = ?", businessID).Count(&recorded).Error; err != nil {
		t.Fatalf("count reminders: %v", err)
	}
	if recorded != 1 {
		t.Fatalf("recorded reminders = %d, want 1", recorded)
	}

	again, err := gen.Run(context.Background())
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if again != 0 {
		t.Fatalf("second run sent = %d, want 0 (dedup)", again)
	}
}

func TestReminderGeneratorSkipsOptOut(t *testing.T) {
	db, businessID := setupInvoicesTestDB(t)
	customerID := seedCustomer(t, db, businessID, 1000)
	if err := db.Model(&customers.Customer{}).Where("id = ?", customerID).
		Updates(map[string]any{"email": "customer@example.com", "reminders_opt_out": true}).Error; err != nil {
		t.Fatalf("opt out: %v", err)
	}
	now := time.Now()
	seedSale(t, db, businessID, customerID, "credit", 1000, 0, now.AddDate(0, 0, -10), now.AddDate(0, 0, -10))

	sender := &fakeReminderSender{}
	if sent, err := NewReminderGenerator(db, sender, nil, []int{1, 7}).Run(context.Background()); err != nil {
		t.Fatalf("run reminders: %v", err)
	} else if sent != 0 || len(sender.sent) != 0 {
		t.Fatalf("sent=%d, want 0 for opted-out customer", sent)
	}
}

func TestCustomerPaymentAllocatesFIFO(t *testing.T) {
	db, businessID := setupInvoicesTestDB(t)
	customerID := seedCustomer(t, db, businessID, 3000)
	now := time.Now()
	first := seedSale(t, db, businessID, customerID, "credit", 1000, 0, now.AddDate(0, 0, -20), now.AddDate(0, 0, -5))
	second := seedSale(t, db, businessID, customerID, "credit", 2000, 0, now, now.AddDate(0, 0, 10))

	svc := customers.NewService(customers.NewRepository(db))
	if _, err := svc.RecordPayment(customerID, businessID, 1500, "part payment"); err != nil {
		t.Fatalf("record payment: %v", err)
	}

	firstPaid, firstStatus := invoicePaidStatus(t, db, first.ID)
	if firstPaid != 1000 || firstStatus != string(StatusPaid) {
		t.Fatalf("first invoice paid=%d status=%s, want 1000/paid", firstPaid, firstStatus)
	}
	secondPaid, secondStatus := invoicePaidStatus(t, db, second.ID)
	if secondPaid != 500 || secondStatus != string(StatusPartial) {
		t.Fatalf("second invoice paid=%d status=%s, want 500/partial", secondPaid, secondStatus)
	}

	var balance int64
	if err := db.Table("customers").Select("balance").Where("id = ?", customerID).Scan(&balance).Error; err != nil {
		t.Fatalf("load balance: %v", err)
	}
	if balance != 1500 {
		t.Fatalf("balance = %d, want 1500", balance)
	}
}

func TestCustomerAgingBuckets(t *testing.T) {
	db, businessID := setupInvoicesTestDB(t)
	customerID := seedCustomer(t, db, businessID, 3000)
	now := time.Now()
	seedSale(t, db, businessID, customerID, "credit", 1000, 0, now.AddDate(0, 0, -60), now.AddDate(0, 0, -45))
	seedSale(t, db, businessID, customerID, "credit", 2000, 0, now, now.AddDate(0, 0, 5))

	report, err := customers.NewService(customers.NewRepository(db)).GetAging(context.Background(), businessID, now)
	if err != nil {
		t.Fatalf("aging: %v", err)
	}
	if report.Totals[customers.AgingDays31To60] != 1000 {
		t.Fatalf("31-60 total = %d, want 1000", report.Totals[customers.AgingDays31To60])
	}
	if report.Totals[customers.AgingCurrent] != 2000 {
		t.Fatalf("current total = %d, want 2000", report.Totals[customers.AgingCurrent])
	}
}

func invoicePaidStatus(t *testing.T, db *gorm.DB, invoiceID uuid.UUID) (int64, string) {
	t.Helper()
	var row struct {
		AmountPaid int64
		Status     string
	}
	if err := db.Table("invoices").Select("amount_paid, status").Where("id = ?", invoiceID).Scan(&row).Error; err != nil {
		t.Fatalf("load invoice: %v", err)
	}
	return row.AmountPaid, row.Status
}
