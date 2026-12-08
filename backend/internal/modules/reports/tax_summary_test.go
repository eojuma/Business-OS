package reports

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

func setupReportsTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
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
	schemaName := fmt.Sprintf("test_reports_%s", uuid.New().String()[:8])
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
	b := business.Business{ID: uuid.New(), Name: "Reports Test Business"}
	if err := db.Create(&b).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error
	})
	return db, b.ID
}

func TestTaxSummaryNetsReturnsAndWithholding(t *testing.T) {
	db, businessID := setupReportsTestDB(t)
	now := time.Now().UTC()
	productID := uuid.New()
	saleID := uuid.New()
	invoiceID := uuid.New()
	lineID := uuid.New()
	returnID := uuid.New()
	supplierID := uuid.New()
	purchaseID := uuid.New()
	locationID, err := locations.NewRepository(db).Resolve(businessID, nil)
	if err != nil {
		t.Fatalf("resolve location: %v", err)
	}

	steps := []string{
		fmt.Sprintf(`INSERT INTO products (id, business_id, name, unit, price) VALUES ('%s', '%s', 'Cement', 'bag', 1000)`, productID, businessID),
		fmt.Sprintf(`INSERT INTO sales (id, business_id, location_id, total_amount, discount, tax_amount, created_at) VALUES ('%s', '%s', '%s', 1160, 0, 160, '%s')`, saleID, businessID, locationID, now.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO invoices (id, business_id, sale_id, invoice_number, issue_date, due_date, subtotal, discount, tax_amount, total_amount) VALUES ('%s', '%s', '%s', 'INV-2026-0001', '%s', '%s', 1160, 0, 160, 1160)`, invoiceID, businessID, saleID, now.Format(time.RFC3339), now.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO sale_line_items (id, sale_id, product_id, quantity, unit_price, subtotal, tax_name, tax_rate_bps, net_amount, tax_amount) VALUES ('%s', '%s', '%s', 1, 1000, 1160, 'VAT 16%%', 1600, 1000, 160)`, lineID, saleID, productID),
		fmt.Sprintf(`INSERT INTO sale_returns (id, business_id, location_id, sale_id, status, refund_method, refund_amount, tax_amount) VALUES ('%s', '%s', '%s', '%s', 'completed', 'cash', 116, 16)`, returnID, businessID, locationID, saleID),
		fmt.Sprintf(`INSERT INTO sale_return_items (return_id, sale_line_item_id, product_id, quantity, unit_price, subtotal, net_amount, tax_name, tax_rate_bps, tax_amount) VALUES ('%s', '%s', '%s', 1, 1000, 116, 100, 'VAT 16%%', 1600, 16)`, returnID, lineID, productID),
		fmt.Sprintf(`INSERT INTO suppliers (id, business_id, name) VALUES ('%s', '%s', 'Supplier')`, supplierID, businessID),
		fmt.Sprintf(`INSERT INTO purchases (id, business_id, location_id, po_number, supplier_id, status, total_amount, tax_amount, withholding_rate_bps, withholding_tax_amount, received_at) VALUES ('%s', '%s', '%s', 'PO-2026-0001', '%s', 'received', 580, 80, 500, 50, '%s')`, purchaseID, businessID, locationID, supplierID, now.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO purchase_line_items (purchase_id, product_id, quantity, received_qty, unit_cost, net_unit_cost, subtotal, tax_name, tax_rate_bps, net_amount, tax_amount) VALUES ('%s', '%s', 1, 1, 500, 500, 580, 'VAT 16%%', 1600, 500, 80)`, purchaseID, productID),
	}
	for _, step := range steps {
		if err := db.Exec(step).Error; err != nil {
			t.Fatalf("seed: %v\n%s", err, step)
		}
	}

	summary, err := NewRepository(db).TaxSummary(businessID, now.Add(-time.Hour), now.Add(time.Hour), &locationID)
	if err != nil {
		t.Fatalf("TaxSummary() error = %v", err)
	}
	if summary.OutputTax != 144 || summary.InputTax != 80 || summary.WithholdingTax != 50 || summary.NetVATPayable != 64 {
		t.Fatalf("summary = %+v, want output 144 input 80 withholding 50 net 64", summary)
	}

	daily, err := NewRepository(db).DailySalesSummaries(businessID, now.Add(-time.Hour), now.Add(time.Hour), &locationID)
	if err != nil {
		t.Fatalf("DailySalesSummaries() error = %v", err)
	}
	if len(daily) != 1 || daily[0].TotalRevenue != 1044 {
		t.Fatalf("daily = %+v, want one day with revenue 1044", daily)
	}
}
