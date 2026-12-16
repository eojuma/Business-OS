package suppliers

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type testRepository struct {
	suppliers map[uuid.UUID]*Supplier
	payments  map[uuid.UUID][]Payment
	getAging  func(uuid.UUID, time.Time) ([]AgingSupplier, error)
	scorecard *ScorecardData
}

func (r *testRepository) GetAging(_ context.Context, businessID uuid.UUID, asOf time.Time) ([]AgingSupplier, error) {
	if r.getAging != nil {
		return r.getAging(businessID, asOf)
	}
	return nil, nil
}

func TestGetAgingGroupsSuppliersAndTotals(t *testing.T) {
	businessID := uuid.New()
	asOf := time.Date(2026, time.October, 30, 3, 0, 0, 0, time.FixedZone("EAT", 3*60*60))
	dueDate := asOf.AddDate(0, 0, -1)
	buckets := []AgingBucket{AgingCurrent, AgingDays1To30, AgingDays31To60, AgingDays61To90, AgingDays90Plus}
	rows := make([]AgingSupplier, 0, len(buckets)+1)
	for _, bucket := range buckets {
		rows = append(rows, AgingSupplier{ID: uuid.New(), Name: string(bucket), OutstandingBalance: 100, Bucket: bucket})
	}
	rows = append(rows, AgingSupplier{ID: uuid.New(), Name: "Second overdue supplier", OutstandingBalance: 250, DueDate: &dueDate, DaysOverdue: 1, Bucket: AgingDays1To30})
	repo := newTestRepository()
	repo.getAging = func(gotID uuid.UUID, gotAsOf time.Time) ([]AgingSupplier, error) {
		if gotID != businessID || !gotAsOf.Equal(asOf) || gotAsOf.Location() != time.UTC {
			t.Fatalf("aging query = %s, %v; want %s, %v in UTC", gotID, gotAsOf, businessID, asOf)
		}
		return rows, nil
	}
	report, err := NewService(repo).GetAging(context.Background(), businessID, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if !report.AsOf.Equal(asOf) {
		t.Fatalf("as_of = %v, want %v", report.AsOf, asOf)
	}
	groups := map[AgingBucket][]AgingSupplier{
		AgingCurrent: report.Current, AgingDays1To30: report.Days1To30,
		AgingDays31To60: report.Days31To60, AgingDays61To90: report.Days61To90, AgingDays90Plus: report.Days90Plus,
	}
	for _, bucket := range buckets {
		wantCount, wantTotal := 1, int64(100)
		if bucket == AgingDays1To30 {
			wantCount, wantTotal = 2, 350
		}
		if len(groups[bucket]) != wantCount || report.Totals[bucket] != wantTotal {
			t.Fatalf("bucket %s = %d suppliers, %d total; want %d, %d", bucket, len(groups[bucket]), report.Totals[bucket], wantCount, wantTotal)
		}
	}
	got := report.Days1To30[1]
	if got.ID != rows[5].ID || got.Name != rows[5].Name || got.DaysOverdue != 1 || got.DueDate == nil || !got.DueDate.Equal(dueDate) {
		t.Fatalf("supplier details were lost: %+v", got)
	}
}

func TestGetAgingEmptyReportJSON(t *testing.T) {
	report, err := NewService(newTestRepository()).GetAging(context.Background(), uuid.New(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &data); err != nil {
		t.Fatal(err)
	}
	for _, bucket := range []AgingBucket{AgingCurrent, AgingDays1To30, AgingDays31To60, AgingDays61To90, AgingDays90Plus} {
		if string(data[string(bucket)]) != "[]" {
			t.Fatalf("empty bucket %s = %s, want []", bucket, data[string(bucket)])
		}
		if total, ok := report.Totals[bucket]; !ok || total != 0 {
			t.Fatalf("empty total %s = %d, present %v", bucket, total, ok)
		}
	}
}

func TestGetAgingErrors(t *testing.T) {
	queryError := errors.New("query failed")
	for _, tc := range []struct {
		name string
		rows []AgingSupplier
		err  error
		want error
	}{
		{name: "repository failure", err: queryError, want: queryError},
		{name: "total overflow", rows: []AgingSupplier{
			{Bucket: AgingCurrent, OutstandingBalance: math.MaxInt64},
			{Bucket: AgingCurrent, OutstandingBalance: 1},
		}, want: ErrAgingTotalOverflow},
		{name: "unknown bucket", rows: []AgingSupplier{{Bucket: "invalid", OutstandingBalance: 100}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newTestRepository()
			repo.getAging = func(uuid.UUID, time.Time) ([]AgingSupplier, error) { return tc.rows, tc.err }
			report, err := NewService(repo).GetAging(context.Background(), uuid.New(), time.Now())
			if report != nil || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("GetAging = %+v, %v; want nil report and %v", report, err, tc.want)
			}
		})
	}
}

func newTestRepository() *testRepository {
	return &testRepository{
		suppliers: make(map[uuid.UUID]*Supplier),
		payments:  make(map[uuid.UUID][]Payment),
	}
}

func (r *testRepository) Create(s *Supplier) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	r.suppliers[s.ID] = s
	return nil
}

func (r *testRepository) FindByID(id, businessID uuid.UUID) (*Supplier, error) {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID || s.DeletedAt.Valid {
		return nil, gorm.ErrRecordNotFound
	}
	return s, nil
}

func (r *testRepository) List(businessID uuid.UUID, includeArchived bool) ([]Supplier, error) {
	var result []Supplier
	for _, s := range r.suppliers {
		if s.BusinessID != businessID {
			continue
		}
		if s.DeletedAt.Valid && !includeArchived {
			continue
		}
		result = append(result, *s)
	}
	return result, nil
}

func (r *testRepository) ListPaginated(businessID uuid.UUID, page, limit int, search string, includeArchived bool) ([]Supplier, int64, error) {
	term := strings.ToLower(strings.TrimSpace(search))
	var result []Supplier
	for _, s := range r.suppliers {
		if s.BusinessID != businessID {
			continue
		}
		if s.DeletedAt.Valid && !includeArchived {
			continue
		}
		if term != "" && !strings.Contains(strings.ToLower(s.Name+" "+s.Phone+" "+s.Email), term) {
			continue
		}
		result = append(result, *s)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })

	total := int64(len(result))
	start := (page - 1) * limit
	if start > len(result) {
		start = len(result)
	}
	end := start + limit
	if end > len(result) {
		end = len(result)
	}
	return result[start:end], total, nil
}

func (r *testRepository) Update(s *Supplier) error {
	if _, ok := r.suppliers[s.ID]; !ok {
		return gorm.ErrRecordNotFound
	}
	r.suppliers[s.ID] = s
	return nil
}

func (r *testRepository) Delete(id, businessID uuid.UUID) error {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID || s.DeletedAt.Valid {
		return gorm.ErrRecordNotFound
	}
	s.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
	return nil
}

func (r *testRepository) Restore(id, businessID uuid.UUID) error {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID {
		return ErrSupplierNotFound
	}
	s.DeletedAt = gorm.DeletedAt{}
	return nil
}

func (r *testRepository) RecordPayment(id, businessID uuid.UUID, payment *Payment) (*Supplier, error) {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID {
		return nil, gorm.ErrRecordNotFound
	}
	if payment.Amount > s.OutstandingBalance {
		return nil, ErrPaymentExceedsBalance
	}
	s.OutstandingBalance -= payment.Amount
	payment.BusinessID, payment.SupplierID = businessID, id
	if payment.ID == uuid.Nil {
		payment.ID = uuid.New()
	}
	r.payments[id] = append(r.payments[id], *payment)
	return s, nil
}

func (r *testRepository) ListPayments(id, businessID uuid.UUID) ([]Payment, error) {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID {
		return nil, gorm.ErrRecordNotFound
	}
	return r.payments[id], nil
}

func (r *testRepository) AddOutstandingTx(tx *gorm.DB, id, businessID uuid.UUID, amount int64) error {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID {
		return ErrSupplierNotFound
	}
	s.OutstandingBalance += amount
	return nil
}

func (r *testRepository) SetPaymentDueDateTx(_ *gorm.DB, id, businessID uuid.UUID, receivedAt time.Time) (*time.Time, error) {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID {
		return nil, ErrSupplierNotFound
	}
	dueDate, err := DueDateFrom(receivedAt, s.PaymentTerms)
	if err != nil {
		return nil, err
	}
	if s.LastReceivedAt == nil || receivedAt.After(*s.LastReceivedAt) {
		s.DueDate = &dueDate
		s.LastReceivedAt = &receivedAt
	}
	return &dueDate, nil
}

func (r *testRepository) GetScorecardData(_ context.Context, businessID, supplierID uuid.UUID, _, _ time.Time) (*ScorecardData, error) {
	if s, ok := r.suppliers[supplierID]; !ok || s.BusinessID != businessID {
		return nil, ErrSupplierNotFound
	}
	if r.scorecard != nil {
		return r.scorecard, nil
	}
	return &ScorecardData{}, nil
}

func (r *testRepository) UpdateQuality(id, businessID uuid.UUID, rating *int, note string) (*Supplier, error) {
	s, ok := r.suppliers[id]
	if !ok || s.BusinessID != businessID || s.DeletedAt.Valid {
		return nil, ErrSupplierNotFound
	}
	s.QualityRating = rating
	s.QualityNote = note
	return s, nil
}

func TestCreateSupplier(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	input := CreateInput{
		BusinessID: businessID,
		Name:       "Test Supplier",
		Phone:      "1234567890",
		Email:      "test@supplier.com",
		Address:    "123 Test St",
	}

	supplier, err := svc.Create(input)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if supplier.ID == uuid.Nil {
		t.Fatal("expected supplier ID to be set")
	}
	if supplier.BusinessID != businessID {
		t.Fatalf("business_id = %v, want %v", supplier.BusinessID, businessID)
	}
	if supplier.Name != "Test Supplier" {
		t.Fatalf("name = %v, want 'Test Supplier'", supplier.Name)
	}
	if supplier.OutstandingBalance != 0 {
		t.Fatalf("outstanding_balance = %v, want 0", supplier.OutstandingBalance)
	}
}

func TestGetSupplier(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, Name: "Test", OutstandingBalance: 5000}
	repo.suppliers[supplier.ID] = supplier

	got, err := svc.Get(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.Name != "Test" {
		t.Fatalf("name = %v, want 'Test'", got.Name)
	}
	if got.OutstandingBalance != 5000 {
		t.Fatalf("outstanding_balance = %v, want 5000", got.OutstandingBalance)
	}
}

func TestGetSupplierNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	_, err := svc.Get(uuid.New(), uuid.New())
	if err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestListSuppliers(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "A"}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "B"}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "Archived", DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true}}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: uuid.New(), Name: "C"}

	list, err := svc.List(businessID, false)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}

	all, err := svc.List(businessID, true)
	if err != nil {
		t.Fatalf("List with archived failed: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len = %d, want 3 including archived", len(all))
	}
}

func TestListSuppliersPaginated(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "Alpha", Phone: "0700", Email: "alpha@example.com"}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "Bravo", Phone: "0711", Email: "bravo@example.com"}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "Charlie", Phone: "0722", Email: "charlie@example.com"}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: businessID, Name: "Archived", DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true}}
	repo.suppliers[uuid.New()] = &Supplier{BusinessID: uuid.New(), Name: "Other"}

	items, total, err := svc.ListPaginated(businessID, 1, 2, "", false)
	if err != nil {
		t.Fatalf("ListPaginated failed: %v", err)
	}
	if total != 3 || len(items) != 2 || items[0].Name != "Alpha" || items[1].Name != "Bravo" {
		t.Fatalf("page 1 total = %d, len = %d", total, len(items))
	}

	items, total, err = svc.ListPaginated(businessID, 2, 2, "", false)
	if err != nil {
		t.Fatalf("ListPaginated page 2 failed: %v", err)
	}
	if total != 3 || len(items) != 1 || items[0].Name != "Charlie" {
		t.Fatalf("page 2 total = %d, len = %d", total, len(items))
	}

	items, total, err = svc.ListPaginated(businessID, 1, 10, "  bravo  ", false)
	if err != nil {
		t.Fatalf("ListPaginated search failed: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Name != "Bravo" {
		t.Fatalf("search total = %d, len = %d", total, len(items))
	}

	_, total, err = svc.ListPaginated(businessID, 1, 10, "", true)
	if err != nil {
		t.Fatalf("ListPaginated including archived failed: %v", err)
	}
	if total != 4 {
		t.Fatalf("total including archived = %d, want 4", total)
	}
}

func TestUpdateSupplier(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, Name: "Old", Phone: "111"}
	repo.suppliers[supplier.ID] = supplier

	newName := "New Name"
	newPhone := "2222222222"
	updated, err := svc.Update(supplier.ID, businessID, UpdateInput{
		Name:  &newName,
		Phone: &newPhone,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Name != "New Name" {
		t.Fatalf("name = %v, want 'New Name'", updated.Name)
	}
	if updated.Phone != "2222222222" {
		t.Fatalf("phone = %v, want '2222222222'", updated.Phone)
	}
}

func TestUpdateSupplierNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	_, err := svc.Update(uuid.New(), uuid.New(), UpdateInput{})
	if err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestDeleteSupplier(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID}
	repo.suppliers[supplier.ID] = supplier

	err := svc.Delete(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if !supplier.DeletedAt.Valid {
		t.Fatal("supplier should be archived, not removed")
	}
	if _, err := svc.Get(supplier.ID, businessID); err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound after archive, got %v", err)
	}
}

func TestDeleteSupplierNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	if err := svc.Delete(uuid.New(), uuid.New()); err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestRestoreSupplier(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{
		ID:         uuid.New(),
		BusinessID: businessID,
		Name:       "Archived",
		DeletedAt:  gorm.DeletedAt{Time: time.Now(), Valid: true},
	}
	repo.suppliers[supplier.ID] = supplier

	restored, err := svc.Restore(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	if restored.DeletedAt.Valid {
		t.Fatal("supplier should no longer be archived")
	}
	if _, err := svc.Get(supplier.ID, businessID); err != nil {
		t.Fatalf("restored supplier not retrievable: %v", err)
	}
}

func TestRestoreSupplierNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	if _, err := svc.Restore(uuid.New(), uuid.New()); err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestRecordPaymentValid(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, Name: "Test", OutstandingBalance: 10000}
	repo.suppliers[supplier.ID] = supplier

	updated, err := svc.RecordPayment(supplier.ID, businessID, 3000, "Partial payment")
	if err != nil {
		t.Fatalf("RecordPayment failed: %v", err)
	}
	if updated.OutstandingBalance != 7000 {
		t.Fatalf("outstanding_balance = %v, want 7000", updated.OutstandingBalance)
	}
	if len(repo.payments[supplier.ID]) != 1 {
		t.Fatal("payment should be recorded")
	}
	if repo.payments[supplier.ID][0].Amount != 3000 {
		t.Fatalf("payment amount = %v, want 3000", repo.payments[supplier.ID][0].Amount)
	}
	if repo.payments[supplier.ID][0].Note != "Partial payment" {
		t.Fatalf("payment note = %v, want 'Partial payment'", repo.payments[supplier.ID][0].Note)
	}
}

func TestRecordPaymentInvalidAmount(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, OutstandingBalance: 10000}
	repo.suppliers[supplier.ID] = supplier

	_, err := svc.RecordPayment(supplier.ID, businessID, 0, "")
	if err != ErrInvalidPayment {
		t.Fatalf("expected ErrInvalidPayment, got %v", err)
	}

	_, err = svc.RecordPayment(supplier.ID, businessID, -100, "")
	if err != ErrInvalidPayment {
		t.Fatalf("expected ErrInvalidPayment, got %v", err)
	}
}

func TestRecordPaymentExceedsBalance(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, OutstandingBalance: 5000}
	repo.suppliers[supplier.ID] = supplier

	_, err := svc.RecordPayment(supplier.ID, businessID, 6000, "")
	if err != ErrPaymentExceedsBalance {
		t.Fatalf("expected ErrPaymentExceedsBalance, got %v", err)
	}
}

func TestRecordPaymentSupplierNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	_, err := svc.RecordPayment(uuid.New(), uuid.New(), 1000, "")
	if err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestListPayments(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID}
	repo.suppliers[supplier.ID] = supplier
	repo.payments[supplier.ID] = []Payment{
		{ID: uuid.New(), Amount: 1000, Note: "First"},
		{ID: uuid.New(), Amount: 2000, Note: "Second"},
	}

	payments, err := svc.ListPayments(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("ListPayments failed: %v", err)
	}
	if len(payments) != 2 {
		t.Fatalf("len = %d, want 2", len(payments))
	}
	if payments[0].Amount != 1000 || payments[1].Amount != 2000 {
		t.Fatalf("expected insertion order [1000, 2000], got [%v, %v]", payments[0].Amount, payments[1].Amount)
	}
}

func TestDueDateFrom(t *testing.T) {
	received := time.Date(2026, time.January, 10, 14, 30, 0, 0, time.UTC)
	tests := []struct {
		terms    string
		wantDays int
	}{
		{PaymentTermsDueOnReceipt, 0},
		{PaymentTermsNet15, 15},
		{PaymentTermsNet30, 30},
		{PaymentTermsNet45, 45},
		{PaymentTermsNet60, 60},
		{PaymentTermsNet90, 90},
	}
	for _, tt := range tests {
		got, err := DueDateFrom(received, tt.terms)
		if err != nil {
			t.Fatalf("DueDateFrom(%q) failed: %v", tt.terms, err)
		}
		want := received.AddDate(0, 0, tt.wantDays)
		if !got.Equal(want) {
			t.Fatalf("DueDateFrom(%q) = %v, want %v", tt.terms, got, want)
		}
	}
}

func TestDueDateFromInvalidTerms(t *testing.T) {
	_, err := DueDateFrom(time.Now(), "net7")
	if err != ErrInvalidPaymentTerms {
		t.Fatalf("expected ErrInvalidPaymentTerms, got %v", err)
	}
}

func TestCreateSupplierDefaultsPaymentTerms(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	supplier, err := svc.Create(CreateInput{BusinessID: uuid.New(), Name: "Default Terms"})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if supplier.PaymentTerms != PaymentTermsDefault {
		t.Fatalf("payment_terms = %q, want %q", supplier.PaymentTerms, PaymentTermsDefault)
	}
}

func TestCreateSupplierWithPaymentTerms(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	supplier, err := svc.Create(CreateInput{BusinessID: uuid.New(), Name: "Net60", PaymentTerms: PaymentTermsNet60})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if supplier.PaymentTerms != PaymentTermsNet60 {
		t.Fatalf("payment_terms = %q, want %q", supplier.PaymentTerms, PaymentTermsNet60)
	}
}

func TestCreateSupplierInvalidPaymentTerms(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	_, err := svc.Create(CreateInput{BusinessID: uuid.New(), Name: "Bad Terms", PaymentTerms: "net7"})
	if err != ErrInvalidPaymentTerms {
		t.Fatalf("expected ErrInvalidPaymentTerms, got %v", err)
	}
}

func TestUpdateSupplierPaymentTerms(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, Name: "Test", PaymentTerms: PaymentTermsNet30}
	repo.suppliers[supplier.ID] = supplier

	terms := PaymentTermsNet90
	updated, err := svc.Update(supplier.ID, businessID, UpdateInput{PaymentTerms: &terms})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.PaymentTerms != PaymentTermsNet90 {
		t.Fatalf("payment_terms = %q, want %q", updated.PaymentTerms, PaymentTermsNet90)
	}
}

func TestUpdateSupplierInvalidPaymentTerms(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo)

	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, Name: "Test", PaymentTerms: PaymentTermsNet30}
	repo.suppliers[supplier.ID] = supplier

	terms := "net7"
	_, err := svc.Update(supplier.ID, businessID, UpdateInput{PaymentTerms: &terms})
	if err != ErrInvalidPaymentTerms {
		t.Fatalf("expected ErrInvalidPaymentTerms, got %v", err)
	}
	if supplier.PaymentTerms != PaymentTermsNet30 {
		t.Fatalf("payment_terms should be unchanged, got %q", supplier.PaymentTerms)
	}
}

func TestSetPaymentDueDateTx(t *testing.T) {
	repo := newTestRepository()
	businessID := uuid.New()
	supplier := &Supplier{ID: uuid.New(), BusinessID: businessID, Name: "Test", PaymentTerms: PaymentTermsNet45}
	repo.suppliers[supplier.ID] = supplier

	received := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	dueDate, err := repo.SetPaymentDueDateTx(nil, supplier.ID, businessID, received)
	if err != nil {
		t.Fatalf("SetPaymentDueDateTx failed: %v", err)
	}
	want := received.AddDate(0, 0, 45)
	if dueDate == nil || !dueDate.Equal(want) {
		t.Fatalf("due_date = %v, want %v", dueDate, want)
	}
	if supplier.DueDate == nil || !supplier.DueDate.Equal(want) {
		t.Fatalf("supplier due_date not updated, got %v", supplier.DueDate)
	}
}

func TestSetPaymentDueDateSupplierNotFound(t *testing.T) {
	repo := newTestRepository()
	_, err := repo.SetPaymentDueDateTx(nil, uuid.New(), uuid.New(), time.Now())
	if err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestGetScorecardCombinesAvailableMetrics(t *testing.T) {
	businessID := uuid.New()
	supplierID := uuid.New()
	repo := newTestRepository()
	rating := 4
	repo.suppliers[supplierID] = &Supplier{
		ID: supplierID, BusinessID: businessID, Name: acmeSupplierName,
		QualityRating: &rating, QualityNote: "Reliable packaging",
	}
	productA, productB := uuid.New(), uuid.New()
	repo.scorecard = &ScorecardData{
		Delivery: DeliveryMetrics{Evaluated: 4, OnTime: 3, Late: 1, DaysLate: 2, Pending: 1},
		PriceLines: []PriceLine{
			{ProductID: productA, ProductName: "Coffee", UnitCost: 100, Quantity: 10, PurchasedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)},
			{ProductID: productA, ProductName: "Coffee", UnitCost: 110, Quantity: 10, PurchasedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)},
			{ProductID: productB, ProductName: "Sugar", UnitCost: 50, Quantity: 4, PurchasedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)},
		},
		Quality: QualityMetrics{OrderedUnits: 10, RejectedUnits: 1},
		DeliveryTrends: []DeliveryTrendRow{
			{Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Delivered: 4, OnTime: 3},
		},
		QualityTrends: []QualityTrendRow{
			{Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), OrderedUnits: 10, RejectedUnits: 1},
		},
	}

	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	card, err := NewService(repo).GetScorecard(context.Background(), businessID, supplierID, 6, now)
	if err != nil {
		t.Fatalf("GetScorecard: %v", err)
	}

	if card.SupplierName != acmeSupplierName || card.Period.Months != 6 {
		t.Fatalf("unexpected scorecard header: %+v", card)
	}
	wantFrom := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if !card.Period.From.Equal(wantFrom) || !card.Period.To.Equal(now) {
		t.Fatalf("period = %v..%v, want %v..%v", card.Period.From, card.Period.To, wantFrom, now)
	}

	if card.Delivery.OnTimeRate == nil || *card.Delivery.OnTimeRate != 75 {
		t.Fatalf("on-time rate = %v, want 75", card.Delivery.OnTimeRate)
	}
	if card.Delivery.AverageDaysLate != 2 {
		t.Fatalf("average days late = %v, want 2", card.Delivery.AverageDaysLate)
	}
	if card.Delivery.Pending != 1 {
		t.Fatalf("pending = %d, want 1", card.Delivery.Pending)
	}

	if card.Price.StabilityScore == nil || *card.Price.StabilityScore != 90 {
		t.Fatalf("stability score = %v, want 90", card.Price.StabilityScore)
	}
	if len(card.Price.Products) != 2 {
		t.Fatalf("price products = %d, want 2", len(card.Price.Products))
	}
	coffee := card.Price.Products[0]
	if coffee.AverageCost != 105 || coffee.LastCost != 110 || coffee.MinCost != 100 || coffee.MaxCost != 110 {
		t.Fatalf("coffee aggregate = %+v", coffee)
	}
	if coffee.VariancePct == nil || *coffee.VariancePct != 10 {
		t.Fatalf("coffee variance = %v, want 10", coffee.VariancePct)
	}

	if card.Quality.ManualRating == nil || *card.Quality.ManualRating != 4 {
		t.Fatalf("manual rating = %v, want 4", card.Quality.ManualRating)
	}
	if card.Quality.AccuracyRate == nil || *card.Quality.AccuracyRate != 90 {
		t.Fatalf("accuracy rate = %v, want 90", card.Quality.AccuracyRate)
	}
	if card.Quality.Score == nil || *card.Quality.Score != 82.5 {
		t.Fatalf("quality score = %v, want 82.5", card.Quality.Score)
	}

	if card.OverallScore == nil || *card.OverallScore != 81.8 {
		t.Fatalf("overall score = %v, want 81.8", card.OverallScore)
	}
	if card.Grade != "B" {
		t.Fatalf("grade = %q, want B", card.Grade)
	}
	if len(card.Trends) != 6 {
		t.Fatalf("trends = %d, want 6 months", len(card.Trends))
	}
	last := card.Trends[len(card.Trends)-1]
	if last.Month != "2026-11" || last.OnTimeRate == nil || *last.OnTimeRate != 75 {
		t.Fatalf("last trend = %+v, want 2026-11 at 75", last)
	}
	if last.AccuracyRate == nil || *last.AccuracyRate != 90 {
		t.Fatalf("last trend accuracy = %v, want 90", last.AccuracyRate)
	}
}

func TestGetScorecardHandlesMissingData(t *testing.T) {
	businessID := uuid.New()
	supplierID := uuid.New()
	repo := newTestRepository()
	repo.suppliers[supplierID] = &Supplier{ID: supplierID, BusinessID: businessID, Name: "New Supplier"}

	card, err := NewService(repo).GetScorecard(context.Background(), businessID, supplierID, 6, time.Now())
	if err != nil {
		t.Fatalf("GetScorecard: %v", err)
	}
	if card.Delivery.OnTimeRate != nil || card.Price.StabilityScore != nil || card.Quality.Score != nil || card.OverallScore != nil {
		t.Fatalf("scores should be nil without data: %+v", card)
	}
	if card.Grade != "" {
		t.Fatalf("grade = %q, want empty", card.Grade)
	}
}

func TestGetScorecardValidatesRange(t *testing.T) {
	businessID := uuid.New()
	supplierID := uuid.New()
	repo := newTestRepository()
	repo.suppliers[supplierID] = &Supplier{ID: supplierID, BusinessID: businessID, Name: "Acme"}
	service := NewService(repo)

	for _, months := range []int{0, -1, 25} {
		if _, err := service.GetScorecard(context.Background(), businessID, supplierID, months, time.Now()); err != ErrInvalidScorecardRange {
			t.Fatalf("months %d: error = %v, want %v", months, err, ErrInvalidScorecardRange)
		}
	}

	otherSupplier := uuid.New()
	if _, err := service.GetScorecard(context.Background(), businessID, otherSupplier, 6, time.Now()); err != ErrSupplierNotFound {
		t.Fatalf("missing supplier error = %v, want %v", err, ErrSupplierNotFound)
	}
}

func TestUpdateQualityStoresAndClearsRating(t *testing.T) {
	businessID := uuid.New()
	supplierID := uuid.New()
	repo := newTestRepository()
	repo.suppliers[supplierID] = &Supplier{ID: supplierID, BusinessID: businessID, Name: "Acme"}
	service := NewService(repo)

	updated, err := service.UpdateQuality(supplierID, businessID, 5, "  Excellent batch consistency  ")
	if err != nil {
		t.Fatalf("UpdateQuality: %v", err)
	}
	if updated.QualityRating == nil || *updated.QualityRating != 5 {
		t.Fatalf("rating = %v, want 5", updated.QualityRating)
	}
	if updated.QualityNote != "Excellent batch consistency" {
		t.Fatalf("note = %q, want trimmed note", updated.QualityNote)
	}

	cleared, err := service.UpdateQuality(supplierID, businessID, 0, "")
	if err != nil {
		t.Fatalf("clear quality: %v", err)
	}
	if cleared.QualityRating != nil {
		t.Fatalf("rating = %v, want nil", cleared.QualityRating)
	}

	for _, rating := range []int{-1, 6} {
		if _, err := service.UpdateQuality(supplierID, businessID, rating, ""); err != ErrInvalidQualityRating {
			t.Fatalf("rating %d: error = %v, want %v", rating, err, ErrInvalidQualityRating)
		}
	}
}
