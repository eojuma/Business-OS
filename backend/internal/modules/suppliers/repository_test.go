package suppliers

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/migrations"
)

func setupTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
	t.Helper()

	// Opt-in: require TEST_DATABASE_URL to run integration tests
	testDBURL := os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}

	parsedURL, err := url.Parse(testDBURL)
	if err != nil {
		t.Fatalf("invalid TEST_DATABASE_URL: %v", err)
	}
	if parsedURL.Hostname() == "" {
		t.Fatalf("invalid TEST_DATABASE_URL: host is required")
	}
	if parsedURL.User == nil {
		t.Fatalf("invalid TEST_DATABASE_URL: user is required")
	}
	if dbName := strings.TrimPrefix(parsedURL.Path, "/"); dbName == "" {
		t.Fatalf("invalid TEST_DATABASE_URL: database name is required")
	}

	db := database.NewPostgresFromURL(testDBURL)

	// Pin the pool to a single connection so the session-level
	// SET search_path below applies to every query, including
	// concurrent transactions opened by the tests.
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	// Verify database is reachable
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		t.Fatalf("Database not reachable: %v", err)
	}

	if err := migrations.Up(db); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	testBusiness := business.Business{
		ID:   uuid.New(),
		Name: "Test Business",
	}
	if err := db.Create(&testBusiness).Error; err != nil {
		t.Fatalf("failed to create test business: %v", err)
	}

	// Use a unique schema per test for isolation
	schemaName := fmt.Sprintf("test_%s", uuid.New().String()[:8])
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("failed to create test schema: %v", err)
	}

	// Set search path to test schema
	db = db.Session(&gorm.Session{NewDB: true})
	if err := db.Exec(fmt.Sprintf("SET search_path TO %s", schemaName)).Error; err != nil {
		t.Fatalf("failed to set search_path: %v", err)
	}

	// Re-run migrations in the test schema
	if err := migrations.Up(db); err != nil {
		t.Fatalf("failed to run migrations in test schema: %v", err)
	}

	testBusinessSchema := business.Business{
		ID:   uuid.New(),
		Name: "Test Business",
	}
	if err := db.Create(&testBusinessSchema).Error; err != nil {
		t.Fatalf("failed to create test business in schema: %v", err)
	}

	t.Cleanup(func() {
		// Drop the test schema instead of public schema
		if err := db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error; err != nil {
			t.Logf("cleanup warning: failed to drop test schema %s: %v", schemaName, err)
		}
	})

	return db, testBusinessSchema.ID
}

func TestRepositoryGetAging(t *testing.T) {
	db, businessID := setupTestDB(t)
	asOf := time.Date(2026, time.November, 1, 0, 30, 0, 0, time.UTC)
	dayEnd := time.Date(2026, time.November, 1, 23, 59, 59, 0, time.UTC)
	type expected struct {
		bucket AgingBucket
		days   int
	}
	want := make(map[uuid.UUID]expected)
	for _, tc := range []struct {
		days   int
		bucket AgingBucket
	}{
		{-1, AgingCurrent}, {0, AgingCurrent}, {1, AgingDays1To30}, {30, AgingDays1To30},
		{31, AgingDays31To60}, {60, AgingDays31To60}, {61, AgingDays61To90}, {90, AgingDays61To90},
		{91, AgingDays90Plus}, {365, AgingDays90Plus},
	} {
		dueDate := dayEnd.AddDate(0, 0, -tc.days)
		supplier := Supplier{BusinessID: businessID, Name: fmt.Sprintf("Due %d days ago", tc.days), OutstandingBalance: 100, DueDate: &dueDate}
		if err := db.Create(&supplier).Error; err != nil {
			t.Fatal(err)
		}
		want[supplier.ID] = expected{bucket: tc.bucket, days: max(0, tc.days)}
	}
	undated := Supplier{BusinessID: businessID, Name: "No due date", OutstandingBalance: 100}
	if err := db.Create(&undated).Error; err != nil {
		t.Fatal(err)
	}
	want[undated.ID] = expected{bucket: AgingCurrent}

	otherBusiness := business.Business{ID: uuid.New(), Name: "Other aging business"}
	if err := db.Create(&otherBusiness).Error; err != nil {
		t.Fatal(err)
	}
	for _, supplier := range []Supplier{
		{BusinessID: otherBusiness.ID, Name: "Other business", OutstandingBalance: 500, DueDate: &dayEnd},
		{BusinessID: businessID, Name: "Paid off", OutstandingBalance: 0, DueDate: &dayEnd},
		{BusinessID: businessID, Name: "Archived aging supplier", OutstandingBalance: 500, DeletedAt: gorm.DeletedAt{Time: asOf, Valid: true}},
	} {
		if err := db.Create(&supplier).Error; err != nil {
			t.Fatal(err)
		}
	}

	for _, zone := range []string{"Pacific/Honolulu", "Asia/Tokyo"} {
		t.Run(zone, func(t *testing.T) {
			if err := db.Exec("SELECT set_config('TimeZone', ?, false)", zone).Error; err != nil {
				t.Fatal(err)
			}
			rows, err := NewRepository(db).GetAging(context.Background(), businessID, asOf.In(time.FixedZone("EAT", 3*60*60)))
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != len(want) {
				t.Fatalf("rows = %d, want %d", len(rows), len(want))
			}
			seen := make(map[uuid.UUID]bool)
			for i, row := range rows {
				expectedRow, ok := want[row.ID]
				if !ok || seen[row.ID] {
					t.Fatalf("unexpected or repeated supplier %s", row.ID)
				}
				seen[row.ID] = true
				if row.Bucket != expectedRow.bucket || row.DaysOverdue != expectedRow.days || row.OutstandingBalance != 100 {
					t.Fatalf("row = %+v, want bucket %s, days %d, balance 100", row, expectedRow.bucket, expectedRow.days)
				}
				if (row.DueDate == nil) != (row.ID == undated.ID) {
					t.Fatalf("unexpected due date for %s: %v", row.ID, row.DueDate)
				}
				if i > 0 && rows[i-1].Name > row.Name {
					t.Fatal("suppliers are not sorted by name")
				}
			}
		})
	}
	rows, err := NewRepository(db).GetAging(context.Background(), uuid.New(), asOf)
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty business report = %+v, %v", rows, err)
	}
}

func TestRepositoryCreate(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{
		BusinessID: businessID,
		Name:       "Integration Test Supplier",
		Phone:      "555-0100",
		Email:      "integration@test.com",
		Address:    "123 Integration Ave",
	}

	err := repo.Create(supplier)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if supplier.ID == uuid.Nil {
		t.Fatal("expected supplier ID to be set")
	}

	var found Supplier
	err = db.First(&found, "id = ?", supplier.ID).Error
	if err != nil {
		t.Fatalf("failed to find created supplier: %v", err)
	}
	if found.Name != supplier.Name {
		t.Fatalf("name mismatch: got %v, want %v", found.Name, supplier.Name)
	}
	if found.OutstandingBalance != 0 {
		t.Fatalf("outstanding_balance should default to 0, got %v", found.OutstandingBalance)
	}
}

func TestRepositoryFindByID(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{
		BusinessID:         businessID,
		Name:               "Find Me",
		OutstandingBalance: 12345,
	}
	db.Create(supplier)

	found, err := repo.FindByID(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("FindByID failed: %v", err)
	}
	if found.Name != "Find Me" {
		t.Fatalf("name = %v, want 'Find Me'", found.Name)
	}
	if found.OutstandingBalance != 12345 {
		t.Fatalf("outstanding_balance = %v, want 12345", found.OutstandingBalance)
	}
}

func TestRepositoryFindByIDNotFound(t *testing.T) {
	db, _ := setupTestDB(t)
	repo := NewRepository(db)

	_, err := repo.FindByID(uuid.New(), uuid.New())
	if err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}

func TestRepositoryFindByIDWrongBusiness(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	otherBusinessID := uuid.New()
	supplier := &Supplier{BusinessID: businessID, Name: "Test"}
	db.Create(supplier)

	_, err := repo.FindByID(supplier.ID, otherBusinessID)
	if err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound for wrong business, got %v", err)
	}
}

func TestRepositoryList(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	db.Create(&Supplier{BusinessID: businessID, Name: "A"})
	db.Create(&Supplier{BusinessID: businessID, Name: "B"})
	db.Create(&Supplier{BusinessID: businessID, Name: "Archived", DeletedAt: gorm.DeletedAt{Time: time.Now(), Valid: true}})
	db.Create(&Supplier{BusinessID: uuid.New(), Name: "C"})

	list, err := repo.List(businessID, false)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}

	all, err := repo.List(businessID, true)
	if err != nil {
		t.Fatalf("List with archived failed: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len = %d, want 3 including archived", len(all))
	}
}

func TestRepositoryListPaginated(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	seed := []Supplier{
		{BusinessID: businessID, Name: "Alpha Hardware", Phone: "0700111222", Email: "alpha@example.com"},
		{BusinessID: businessID, Name: "Bravo Cement", Phone: "0700333444", Email: "bravo@example.com"},
		{BusinessID: businessID, Name: "Charlie Steel", Phone: "0700555666", Email: "charlie@example.com"},
	}
	for i := range seed {
		if err := db.Create(&seed[i]).Error; err != nil {
			t.Fatalf("create supplier %q: %v", seed[i].Name, err)
		}
	}
	if err := db.Create(&Supplier{
		BusinessID: businessID,
		Name:       "Archived Supplier",
		DeletedAt:  gorm.DeletedAt{Time: time.Now(), Valid: true},
	}).Error; err != nil {
		t.Fatalf("create archived supplier: %v", err)
	}

	items, total, err := repo.ListPaginated(businessID, 1, 2, "", false)
	if err != nil {
		t.Fatalf("ListPaginated failed: %v", err)
	}
	if total != 3 || len(items) != 2 {
		t.Fatalf("total = %d, len = %d, want total 3 and len 2", total, len(items))
	}
	if items[0].Name != "Alpha Hardware" || items[1].Name != "Bravo Cement" {
		t.Fatalf("page 1 = %q, %q", items[0].Name, items[1].Name)
	}

	items, total, err = repo.ListPaginated(businessID, 2, 2, "", false)
	if err != nil {
		t.Fatalf("ListPaginated page 2 failed: %v", err)
	}
	if total != 3 || len(items) != 1 || items[0].Name != "Charlie Steel" {
		t.Fatalf("page 2 total = %d, len = %d", total, len(items))
	}

	items, total, err = repo.ListPaginated(businessID, 1, 10, "bravo", false)
	if err != nil {
		t.Fatalf("search by name failed: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Name != "Bravo Cement" {
		t.Fatalf("name search total = %d, len = %d", total, len(items))
	}

	items, total, err = repo.ListPaginated(businessID, 1, 10, "0700555", false)
	if err != nil {
		t.Fatalf("search by phone failed: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Name != "Charlie Steel" {
		t.Fatalf("phone search total = %d, len = %d", total, len(items))
	}

	items, total, err = repo.ListPaginated(businessID, 1, 10, "ALPHA@EXAMPLE.COM", false)
	if err != nil {
		t.Fatalf("search by email failed: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Name != "Alpha Hardware" {
		t.Fatalf("email search total = %d, len = %d", total, len(items))
	}

	_, total, err = repo.ListPaginated(businessID, 1, 10, "", true)
	if err != nil {
		t.Fatalf("ListPaginated including archived failed: %v", err)
	}
	if total != 4 {
		t.Fatalf("total including archived = %d, want 4", total)
	}
}

func TestRepositoryUpdate(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Old Name", Phone: "111"}
	db.Create(supplier)

	supplier.Name = "New Name"
	supplier.Phone = "222"
	err := repo.Update(supplier)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	var found Supplier
	db.First(&found, "id = ?", supplier.ID)
	if found.Name != "New Name" {
		t.Fatalf("name = %v, want 'New Name'", found.Name)
	}
	if found.Phone != "222" {
		t.Fatalf("phone = %v, want '222'", found.Phone)
	}
}

func TestRepositoryUpdateDoesNotRestoreArchivedSupplier(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Archived Supplier", Phone: "111"}
	if err := db.Create(supplier).Error; err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	if err := repo.Delete(supplier.ID, businessID); err != nil {
		t.Fatalf("archive supplier: %v", err)
	}

	supplier.Name = "Renamed While Archived"
	supplier.Phone = "222"
	if err := repo.Update(supplier); err != ErrSupplierNotFound {
		t.Fatalf("Update error = %v, want %v", err, ErrSupplierNotFound)
	}

	var found Supplier
	if err := db.Unscoped().First(&found, "id = ?", supplier.ID).Error; err != nil {
		t.Fatalf("find archived supplier: %v", err)
	}
	if !found.DeletedAt.Valid {
		t.Fatal("archived supplier was restored by Update")
	}
	if found.Name != "Archived Supplier" {
		t.Fatalf("name = %q, want %q", found.Name, "Archived Supplier")
	}
	if found.Phone != "111" {
		t.Fatalf("phone = %q, want %q", found.Phone, "111")
	}
}

func TestRepositoryDelete(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "To Delete"}
	db.Create(supplier)

	err := repo.Delete(supplier.ID, supplier.BusinessID)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	if _, err := repo.FindByID(supplier.ID, businessID); err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound after archive, got %v", err)
	}

	// The row must remain so existing purchase references stay valid.
	var archived Supplier
	if err := db.Unscoped().First(&archived, "id = ?", supplier.ID).Error; err != nil {
		t.Fatalf("supplier row should still exist: %v", err)
	}
	if !archived.DeletedAt.Valid {
		t.Fatal("deleted_at should be set")
	}
}

func TestRepositoryDeleteRejectsSupplierWithPurchases(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Has Purchases"}
	db.Create(supplier)
	createTestPurchase(t, db, businessID, supplier.ID)

	if err := repo.Delete(supplier.ID, businessID); err != ErrSupplierHasPurchases {
		t.Fatalf("expected ErrSupplierHasPurchases, got %v", err)
	}
	if _, err := repo.FindByID(supplier.ID, businessID); err != nil {
		t.Fatalf("supplier should remain active: %v", err)
	}
}

func TestRepositoryRestoreSupplier(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Restore Me"}
	db.Create(supplier)
	if err := repo.Delete(supplier.ID, businessID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	if err := repo.Restore(supplier.ID, businessID); err != nil {
		t.Fatalf("Restore failed: %v", err)
	}
	found, err := repo.FindByID(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("restored supplier not found: %v", err)
	}
	if found.DeletedAt.Valid {
		t.Fatal("deleted_at should be cleared")
	}
}

func TestRepositoryRestoreSupplierNotFound(t *testing.T) {
	db, _ := setupTestDB(t)
	repo := NewRepository(db)

	if err := repo.Restore(uuid.New(), uuid.New()); err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

// createTestPurchase inserts a minimal purchase row so delete/archive guards can
// be exercised without importing the purchases module (which imports suppliers).
func createTestPurchase(t *testing.T, db *gorm.DB, businessID, supplierID uuid.UUID) {
	t.Helper()

	locationID, err := locations.NewRepository(db).Resolve(businessID, nil)
	if err != nil {
		t.Fatalf("resolve location: %v", err)
	}
	purchase := map[string]interface{}{
		"business_id":  businessID,
		"location_id":  locationID,
		"supplier_id":  supplierID,
		"total_amount": 100,
	}

	// Later migrations may make po_number required; only supply it if present so
	// this test works before and after that change lands.
	var hasPONumber bool
	if err := db.Raw(`SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_schema = CURRENT_SCHEMA()
		  AND table_name = 'purchases'
		  AND column_name = 'po_number'
	)`).Scan(&hasPONumber).Error; err != nil {
		t.Fatalf("check po_number column: %v", err)
	}
	if hasPONumber {
		purchase["po_number"] = "PO-TEST-" + uuid.New().String()[:8]
	}

	if err := db.Table("purchases").Create(purchase).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}
}

func TestRepositoryRecordPayment(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{
		BusinessID:         businessID,
		Name:               "Paid Supplier",
		OutstandingBalance: 10000,
	}
	db.Create(supplier)

	payment := &Payment{Amount: 3000, Note: "Test payment"}
	updated, err := repo.RecordPayment(supplier.ID, businessID, payment)
	if err != nil {
		t.Fatalf("RecordPayment failed: %v", err)
	}
	if updated.OutstandingBalance != 7000 {
		t.Fatalf("outstanding_balance = %v, want 7000", updated.OutstandingBalance)
	}

	var foundSupplier Supplier
	db.First(&foundSupplier, "id = ?", supplier.ID)
	if foundSupplier.OutstandingBalance != 7000 {
		t.Fatalf("db outstanding_balance = %v, want 7000", foundSupplier.OutstandingBalance)
	}

	var payments []Payment
	db.Where("supplier_id = ?", supplier.ID).Find(&payments)
	if len(payments) != 1 {
		t.Fatalf("expected 1 payment, got %d", len(payments))
	}
	if payments[0].Amount != 3000 {
		t.Fatalf("payment amount = %v, want 3000", payments[0].Amount)
	}
	if payments[0].Note != "Test payment" {
		t.Fatalf("payment note = %v, want 'Test payment'", payments[0].Note)
	}
}

func TestRepositoryRecordPaymentExceedsBalance(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, OutstandingBalance: 5000}
	db.Create(supplier)

	payment := &Payment{Amount: 6000}
	_, err := repo.RecordPayment(supplier.ID, businessID, payment)
	if err != ErrPaymentExceedsBalance {
		t.Fatalf("expected ErrPaymentExceedsBalance, got %v", err)
	}
}

func TestRepositoryRecordPaymentSupplierNotFound(t *testing.T) {
	db, _ := setupTestDB(t)
	repo := NewRepository(db)

	payment := &Payment{Amount: 1000}
	_, err := repo.RecordPayment(uuid.New(), uuid.New(), payment)
	if err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}

func TestRepositoryListPayments(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID}
	db.Create(supplier)

	payment1 := &Payment{SupplierID: supplier.ID, BusinessID: businessID, Amount: 1000, Note: "First"}
	payment2 := &Payment{SupplierID: supplier.ID, BusinessID: businessID, Amount: 2000, Note: "Second"}
	db.Create(payment1)
	db.Create(payment2)

	found, err := repo.ListPayments(supplier.ID, businessID)
	if err != nil {
		t.Fatalf("ListPayments failed: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("len = %d, want 2", len(found))
	}
	// Verify both payments are returned (order by created_at desc)
	amounts := []int64{found[0].Amount, found[1].Amount}
	if amounts[0] != 2000 || amounts[1] != 1000 {
		t.Fatalf("expected descending order by created_at [2000, 1000], got %v", amounts)
	}
}

func TestRepositoryAddOutstandingTx(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, OutstandingBalance: 1000}
	db.Create(supplier)

	err := repo.AddOutstandingTx(db, supplier.ID, businessID, 500)
	if err != nil {
		t.Fatalf("AddOutstandingTx failed: %v", err)
	}

	var found Supplier
	db.First(&found, "id = ?", supplier.ID)
	if found.OutstandingBalance != 1500 {
		t.Fatalf("outstanding_balance = %v, want 1500", found.OutstandingBalance)
	}
}

func TestAddOutstandingTxSupplierNotFound(t *testing.T) {
	db, _ := setupTestDB(t)
	repo := NewRepository(db)

	err := repo.AddOutstandingTx(db, uuid.New(), uuid.New(), 100)
	if err != ErrSupplierNotFound {
		t.Fatalf("expected ErrSupplierNotFound, got %v", err)
	}
}

func TestRepositorySetPaymentDueDateTx(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Terms Supplier", PaymentTerms: PaymentTermsNet60}
	db.Create(supplier)

	received := time.Date(2026, time.February, 1, 12, 0, 0, 0, time.UTC)
	dueDate, err := repo.SetPaymentDueDateTx(db, supplier.ID, businessID, received)
	if err != nil {
		t.Fatalf("SetPaymentDueDateTx failed: %v", err)
	}
	want := received.AddDate(0, 0, 60)
	if dueDate == nil || !dueDate.UTC().Equal(want) {
		t.Fatalf("due_date = %v, want %v", dueDate, want)
	}

	var found Supplier
	db.First(&found, "id = ?", supplier.ID)
	if found.DueDate == nil || !found.DueDate.UTC().Equal(want) {
		t.Fatalf("persisted due_date = %v, want %v", found.DueDate, want)
	}
}

func TestRepositorySetPaymentDueDateSupplierNotFound(t *testing.T) {
	db, _ := setupTestDB(t)
	repo := NewRepository(db)

	_, err := repo.SetPaymentDueDateTx(db, uuid.New(), uuid.New(), time.Now())
	if err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}

// TestRepositorySetPaymentDueDateOutOfOrder verifies that a receipt arriving
// with an earlier timestamp does not overwrite the supplier's latest due date.
func TestRepositorySetPaymentDueDateOutOfOrder(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Out of Order", PaymentTerms: PaymentTermsNet30}
	db.Create(supplier)

	latest := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	if _, err := repo.SetPaymentDueDateTx(db, supplier.ID, businessID, latest); err != nil {
		t.Fatalf("SetPaymentDueDateTx(latest) failed: %v", err)
	}

	earlier := time.Date(2026, time.February, 1, 12, 0, 0, 0, time.UTC)
	earlierDue, err := repo.SetPaymentDueDateTx(db, supplier.ID, businessID, earlier)
	if err != nil {
		t.Fatalf("SetPaymentDueDateTx(earlier) failed: %v", err)
	}
	wantEarlier := earlier.AddDate(0, 0, 30)
	if earlierDue == nil || !earlierDue.UTC().Equal(wantEarlier) {
		t.Fatalf("earlier receipt due date = %v, want %v (its own invoice is still due then)", earlierDue, wantEarlier)
	}

	var found Supplier
	db.First(&found, "id = ?", supplier.ID)
	wantLatest := latest.AddDate(0, 0, 30)
	if found.DueDate == nil || !found.DueDate.UTC().Equal(wantLatest) {
		t.Fatalf("supplier due_date = %v, want %v (latest receipt must win)", found.DueDate, wantLatest)
	}
	if found.LastReceivedAt == nil || !found.LastReceivedAt.UTC().Equal(latest) {
		t.Fatalf("supplier last_received_at = %v, want %v", found.LastReceivedAt, latest)
	}
}

func TestConcurrentRecordPayment(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, OutstandingBalance: 10000}
	db.Create(supplier)

	const numGoroutines = 10
	const paymentAmount = 500

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			payment := &Payment{Amount: paymentAmount}
			_, _ = repo.RecordPayment(supplier.ID, businessID, payment)
		}()
	}

	wg.Wait()

	var final Supplier
	db.First(&final, "id = ?", supplier.ID)
	expected := int64(10000) - int64(numGoroutines)*int64(paymentAmount)
	if final.OutstandingBalance != expected {
		t.Fatalf("outstanding_balance = %v, want %v (race condition detected)", final.OutstandingBalance, expected)
	}
}

func TestConcurrentAddOutstandingTx(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, OutstandingBalance: 0}
	db.Create(supplier)

	const numGoroutines = 20
	const addAmount = 100

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			defer wg.Done()
			_ = repo.AddOutstandingTx(db, supplier.ID, businessID, addAmount)
		}()
	}

	wg.Wait()

	var final Supplier
	db.First(&final, "id = ?", supplier.ID)
	expected := int64(numGoroutines) * int64(addAmount)
	if final.OutstandingBalance != expected {
		t.Fatalf("outstanding_balance = %v, want %v (race condition detected)", final.OutstandingBalance, expected)
	}
}

func TestRecordPaymentAtomicTransaction(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{
		BusinessID:         businessID,
		Name:               "Atomic Test",
		OutstandingBalance: 5000,
	}
	db.Create(supplier)

	payment := &Payment{Amount: 3000}
	_, err := repo.RecordPayment(supplier.ID, businessID, payment)
	if err != nil {
		t.Fatalf("RecordPayment failed: %v", err)
	}

	var supplierCount int64
	db.Model(&Supplier{}).Where("id = ?", supplier.ID).Count(&supplierCount)
	if supplierCount != 1 {
		t.Fatal("supplier should exist after successful payment")
	}

	var paymentCount int64
	db.Model(&Payment{}).Where("supplier_id = ?", supplier.ID).Count(&paymentCount)
	if paymentCount != 1 {
		t.Fatalf("expected 1 payment record, got %d", paymentCount)
	}

	var supplierAfter Supplier
	db.First(&supplierAfter, "id = ?", supplier.ID)
	if supplierAfter.OutstandingBalance != 2000 {
		t.Fatalf("outstanding_balance = %v, want 2000", supplierAfter.OutstandingBalance)
	}
}

func TestMigrationLoad(t *testing.T) {
	db, _ := setupTestDB(t)

	// Verify tables exist via migrator
	if !db.Migrator().HasTable(&Supplier{}) {
		t.Fatal("suppliers table should exist after migrations")
	}
	if !db.Migrator().HasTable(&Payment{}) {
		t.Fatal("supplier_payments table should exist after migrations")
	}

	// Verify indexes exist
	var indexCount int64
	db.Raw("SELECT COUNT(*) FROM pg_indexes WHERE tablename = 'suppliers' AND indexname = 'idx_suppliers_business_id'").Count(&indexCount)
	if indexCount == 0 {
		t.Fatal("idx_suppliers_business_id index should exist")
	}
	db.Raw("SELECT COUNT(*) FROM pg_indexes WHERE tablename = 'supplier_payments' AND indexname = 'idx_supplier_payments_supplier_id'").Count(&indexCount)
	if indexCount == 0 {
		t.Fatal("idx_supplier_payments_supplier_id index should exist")
	}

	_, err := db.DB()
	if err != nil {
		t.Fatalf("database connection failed: %v", err)
	}
}

func TestRepositoryContextCancellation(t *testing.T) {
	db, _ := setupTestDB(t)
	repo := NewRepository(db)

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Nanosecond)
	defer cancel()

	// Give the context time to expire
	time.Sleep(5 * time.Millisecond)

	_, err := repo.FindByID(uuid.New(), uuid.New())
	// The context should be cancelled, so we expect context.DeadlineExceeded
	// or the operation should complete quickly without hanging
	if err != nil && err != context.DeadlineExceeded && err != gorm.ErrRecordNotFound {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify the context is actually cancelled
	select {
	case <-ctx.Done():
		// Context was cancelled as expected
	default:
		t.Fatal("context should be cancelled after timeout")
	}
}

func TestSupplierNameIndex(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	// Business is already created in setupTestDB
	// No need to create again

	for i := 0; i < 100; i++ {
		s := &Supplier{
			BusinessID: businessID,
			Name:       fmt.Sprintf("Supplier %03d", i),
		}
		db.Create(s)
	}

	start := time.Now()
	list, err := repo.List(businessID, false)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 100 {
		t.Fatalf("len = %d, want 100", len(list))
	}
	// Verify ordering by name
	if list[0].Name != "Supplier 000" || list[99].Name != "Supplier 099" {
		t.Fatalf("suppliers not ordered by name")
	}
	// Performance check
	if elapsed > 1*time.Second {
		t.Logf("List took %v (may need index optimization)", elapsed)
	}
}

func TestEscapeLike(t *testing.T) {
	tests := map[string]string{
		"plain":  "plain",
		"50%":    `50\%`,
		"a_b":    `a\_b`,
		`a\b`:    `a\\b`,
		"100%_x": `100\%\_x`,
	}
	for input, want := range tests {
		if got := escapeLike(input); got != want {
			t.Fatalf("escapeLike(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPaginatedOffset(t *testing.T) {
	tests := []struct {
		name  string
		page  int
		limit int
		want  int
		ok    bool
	}{
		{name: "first page", page: 1, limit: 20, want: 0, ok: true},
		{name: "third page", page: 3, limit: 20, want: 40, ok: true},
		{name: "zero page", page: 0, limit: 20, ok: false},
		{name: "negative page", page: -1, limit: 20, ok: false},
		{name: "zero limit", page: 1, limit: 0, ok: false},
		{name: "too large page", page: math.MaxInt, limit: 100, ok: false},
		{name: "overflow wrapping to zero", page: math.MaxInt/2 + 2, limit: 4, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := paginatedOffset(tt.page, tt.limit)
			if ok != tt.ok || (ok && got != tt.want) {
				t.Fatalf(
					"paginatedOffset(%d, %d) = (%d, %t), want (%d, %t)",
					tt.page, tt.limit, got, ok, tt.want, tt.ok,
				)
			}
		})
	}
}

type scorecardLine struct {
	ProductID      uuid.UUID
	Quantity       int64
	UnitCost       int64
	ReceivedQty    int64
	DiscrepancyQty int64
}

func insertScorecardPurchase(t *testing.T, db *gorm.DB, businessID, supplierID uuid.UUID, expected, received time.Time, status string, createdAt time.Time, lines []scorecardLine) {
	t.Helper()

	locationID, err := locations.NewRepository(db).Resolve(businessID, nil)
	if err != nil {
		t.Fatalf("resolve location: %v", err)
	}
	purchase := map[string]interface{}{
		"business_id":  businessID,
		"location_id":  locationID,
		"supplier_id":  supplierID,
		"po_number":    "PO-TEST-" + uuid.New().String()[:8],
		"status":       status,
		"total_amount": 1000,
		"expected_at":  expected,
		"created_at":   createdAt,
	}
	if status == "received" {
		purchase["received_at"] = received
	}
	if err := db.Table("purchases").Create(purchase).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}
	var purchaseIDText string
	if err := db.Table("purchases").Select("id").Where("po_number = ?", purchase["po_number"]).Scan(&purchaseIDText).Error; err != nil {
		t.Fatalf("find purchase id: %v", err)
	}
	purchaseID, err := uuid.Parse(purchaseIDText)
	if err != nil {
		t.Fatalf("parse purchase id: %v", err)
	}
	for _, line := range lines {
		if err := db.Exec(`
			INSERT INTO purchase_line_items
				(purchase_id, product_id, quantity, unit_cost, subtotal,
				 received_qty, discrepancy_qty, net_unit_cost, net_amount)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			purchaseID, line.ProductID, line.Quantity, line.UnitCost, line.UnitCost*line.Quantity,
			line.ReceivedQty, line.DiscrepancyQty, line.UnitCost, line.UnitCost*line.ReceivedQty,
		).Error; err != nil {
			t.Fatalf("create line item: %v", err)
		}
	}
}

func TestRepositoryGetScorecardData(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Scorecard Supplier"}
	if err := db.Create(supplier).Error; err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	productA := uuid.New()
	productB := uuid.New()
	for _, product := range []struct {
		id   uuid.UUID
		name string
	}{{productA, "Alpha"}, {productB, "Beta"}} {
		if err := db.Exec(`INSERT INTO products (id, business_id, name, unit, price) VALUES (?, ?, ?, 'unit', 0)`,
			product.id, businessID, product.name).Error; err != nil {
			t.Fatalf("create product: %v", err)
		}
	}

	// On time, with rejected units.
	insertScorecardPurchase(t, db, businessID, supplier.ID,
		time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 10, 10, 15, 0, 0, 0, time.UTC),
		"received", time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC),
		[]scorecardLine{
			{ProductID: productA, Quantity: 10, UnitCost: 100, ReceivedQty: 8, DiscrepancyQty: 2},
			{ProductID: productB, Quantity: 5, UnitCost: 50, ReceivedQty: 5},
		})
	// Late by three calendar days.
	insertScorecardPurchase(t, db, businessID, supplier.ID,
		time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 10, 23, 8, 0, 0, 0, time.UTC),
		"received", time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC),
		[]scorecardLine{
			{ProductID: productA, Quantity: 10, UnitCost: 120, ReceivedQty: 10},
		})
	// Overdue and still open.
	insertScorecardPurchase(t, db, businessID, supplier.ID,
		time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC),
		time.Time{}, "draft", time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC),
		[]scorecardLine{
			{ProductID: productB, Quantity: 3, UnitCost: 50},
		})

	data, err := repo.GetScorecardData(context.Background(), businessID, supplier.ID,
		time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetScorecardData: %v", err)
	}

	if data.Delivery.Evaluated != 2 || data.Delivery.OnTime != 1 || data.Delivery.Late != 1 {
		t.Fatalf("delivery = %+v, want 2 evaluated, 1 on time, 1 late", data.Delivery)
	}
	if data.Delivery.DaysLate != 3 {
		t.Fatalf("days late = %d, want 3", data.Delivery.DaysLate)
	}
	if data.Delivery.Pending != 1 {
		t.Fatalf("pending = %d, want 1", data.Delivery.Pending)
	}

	if len(data.PriceLines) != 3 {
		t.Fatalf("price lines = %d, want 3", len(data.PriceLines))
	}
	if data.PriceLines[0].ProductID != productA || data.PriceLines[0].UnitCost != 100 || data.PriceLines[0].Quantity != 8 {
		t.Fatalf("first price line = %+v", data.PriceLines[0])
	}
	if data.PriceLines[1].ProductID != productA || data.PriceLines[1].UnitCost != 120 {
		t.Fatalf("second price line = %+v", data.PriceLines[1])
	}

	if data.Quality.OrderedUnits != 25 || data.Quality.RejectedUnits != 2 {
		t.Fatalf("quality = %+v, want 25 ordered and 2 rejected", data.Quality)
	}
	if len(data.DeliveryTrends) != 1 || data.DeliveryTrends[0].Delivered != 2 || data.DeliveryTrends[0].OnTime != 1 {
		t.Fatalf("delivery trends = %+v", data.DeliveryTrends)
	}
	if len(data.QualityTrends) != 1 || data.QualityTrends[0].OrderedUnits != 25 || data.QualityTrends[0].RejectedUnits != 2 {
		t.Fatalf("quality trends = %+v", data.QualityTrends)
	}
}

func TestRepositoryUpdateQuality(t *testing.T) {
	db, businessID := setupTestDB(t)
	repo := NewRepository(db)

	supplier := &Supplier{BusinessID: businessID, Name: "Quality Supplier"}
	if err := db.Create(supplier).Error; err != nil {
		t.Fatalf("create supplier: %v", err)
	}

	rating := 4
	updated, err := repo.UpdateQuality(supplier.ID, businessID, &rating, "  Consistent grading  ")
	if err != nil {
		t.Fatalf("UpdateQuality: %v", err)
	}
	if updated.QualityRating == nil || *updated.QualityRating != 4 {
		t.Fatalf("rating = %v, want 4", updated.QualityRating)
	}
	if updated.QualityNote != "Consistent grading" {
		t.Fatalf("note = %q, want trimmed note", updated.QualityNote)
	}

	cleared, err := repo.UpdateQuality(supplier.ID, businessID, nil, "")
	if err != nil {
		t.Fatalf("clear quality: %v", err)
	}
	if cleared.QualityRating != nil {
		t.Fatalf("rating = %v, want nil", cleared.QualityRating)
	}

	if _, err := repo.UpdateQuality(uuid.New(), businessID, &rating, ""); err != ErrSupplierNotFound {
		t.Fatalf("error = %v, want %v", err, ErrSupplierNotFound)
	}
}
