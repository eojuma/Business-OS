package finance

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupForecastTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
	t.Helper()
	testDBURL := os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}
	parsedURL, err := url.Parse(testDBURL)
	if err != nil || parsedURL.Hostname() == "" || parsedURL.User == nil {
		t.Fatalf("invalid TEST_DATABASE_URL: %v", err)
	}
	if dbName := strings.TrimPrefix(parsedURL.Path, "/"); dbName == "" {
		t.Fatal("invalid TEST_DATABASE_URL: database name is required")
	}
	db := database.NewPostgresFromURL(testDBURL)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		t.Fatalf("database not reachable: %v", err)
	}
	schemaName := fmt.Sprintf("test_forecast_%s", uuid.New().String()[:8])
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	db = db.Session(&gorm.Session{NewDB: true})
	if err := db.Exec(fmt.Sprintf("SET search_path TO %s", schemaName)).Error; err != nil {
		t.Fatalf("set search_path: %v", err)
	}
	if err := migrations.Up(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	b := business.Business{ID: uuid.New(), Name: "Forecast Business"}
	if err := db.Create(&b).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error })
	return db, b.ID
}

func TestForecastSourcesCollectsReceivablesPayablesAndRecurringCosts(t *testing.T) {
	db, businessID := setupForecastTestDB(t)
	now := time.Date(2026, time.December, 8, 9, 0, 0, 0, time.UTC)
	locationID, err := locations.NewRepository(db).Resolve(businessID, nil)
	if err != nil {
		t.Fatalf("resolve location: %v", err)
	}
	productID := uuid.New()
	customerID := uuid.New()
	supplierID := uuid.New()
	saleID := uuid.New()
	invoiceID := uuid.New()
	purchaseID := uuid.New()
	steps := []string{
		fmt.Sprintf(`INSERT INTO products (id, business_id, name, unit, price) VALUES ('%s', '%s', 'Cement', 'bag', 1000)`, productID, businessID),
		fmt.Sprintf(`INSERT INTO customers (id, business_id, name) VALUES ('%s', '%s', 'Customer')`, customerID, businessID),
		fmt.Sprintf(`INSERT INTO sales (id, business_id, location_id, customer_id, total_amount, discount) VALUES ('%s', '%s', '%s', '%s', 1000, 0)`, saleID, businessID, locationID, customerID),
		fmt.Sprintf(`INSERT INTO invoices (id, business_id, sale_id, invoice_number, customer_id, issue_date, due_date, subtotal, discount, total_amount, amount_paid, status) VALUES ('%s', '%s', '%s', 'INV-F1', '%s', '%s', '%s', 1000, 0, 1000, 200, 'partial')`, invoiceID, businessID, saleID, customerID, now.Format(time.RFC3339), now.AddDate(0, 0, 5).Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO suppliers (id, business_id, name) VALUES ('%s', '%s', 'Supplier')`, supplierID, businessID),
		fmt.Sprintf(`INSERT INTO purchases (id, business_id, location_id, po_number, supplier_id, status, total_amount, amount_paid, received_at, due_date) VALUES ('%s', '%s', '%s', 'PO-F1', '%s', 'received', 800, 100, '%s', '%s')`, purchaseID, businessID, locationID, supplierID, now.Format(time.RFC3339), now.AddDate(0, 0, 10).Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO expenses (business_id, category, amount, incurred_at) VALUES ('%s', 'Rent', 9000, '%s')`, businessID, now.AddDate(0, 0, -10).Format(time.RFC3339)),
	}
	for _, step := range steps {
		if err := db.Exec(step).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	sources, err := NewRepository(db).ForecastSources(businessID, &locationID, now, 90)
	if err != nil {
		t.Fatalf("ForecastSources() error = %v", err)
	}
	if len(sources.Receivables) != 1 || sources.Receivables[0].Amount != 800 {
		t.Fatalf("receivables = %+v", sources.Receivables)
	}
	if len(sources.Payables) != 1 || sources.Payables[0].Amount != 700 {
		t.Fatalf("payables = %+v", sources.Payables)
	}
	if len(sources.Recurring) != 1 || sources.Recurring[0].HistoricalTotal != 9000 {
		t.Fatalf("recurring = %+v", sources.Recurring)
	}
}
