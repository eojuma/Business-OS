package exports

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/finance"
	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/purchases"
	"github.com/businessos/backend/internal/modules/sales"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupExportTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
	t.Helper()

	testDBURL := os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}
	parsedURL, err := url.Parse(testDBURL)
	if err != nil {
		t.Fatalf("invalid TEST_DATABASE_URL: %v", err)
	}
	if parsedURL.Hostname() == "" || parsedURL.User == nil || strings.TrimPrefix(parsedURL.Path, "/") == "" {
		t.Fatalf("invalid TEST_DATABASE_URL")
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

	schemaName := fmt.Sprintf("test_exports_%s", uuid.New().String()[:8])
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("create schema: %v", err)
	}
	db = db.Session(&gorm.Session{NewDB: true})
	if err := db.Exec(fmt.Sprintf("SET search_path TO %s", schemaName)).Error; err != nil {
		t.Fatalf("set search_path: %v", err)
	}
	if err := migrations.Up(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error; err != nil {
			t.Logf("cleanup warning: %v", err)
		}
	})

	tenant := business.Business{ID: uuid.New(), Name: "Export Test"}
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	return db, tenant.ID
}

func TestRepositoryStreamingFilters(t *testing.T) {
	db, businessID := setupExportTestDB(t)
	repo := NewRepository(db)
	ctx := context.Background()

	location := locations.Location{BusinessID: businessID, Name: "Main", Active: true, IsDefault: true}
	if err := db.Create(&location).Error; err != nil {
		t.Fatalf("create location: %v", err)
	}
	activeSupplier := suppliers.Supplier{BusinessID: businessID, Name: "Cement Supplier", PaymentTerms: "net30", QualityRating: intPtr(4)}
	archivedSupplier := suppliers.Supplier{BusinessID: businessID, Name: "Archived Supplier", PaymentTerms: "net30"}
	if err := db.Create(&activeSupplier).Error; err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	if err := db.Create(&archivedSupplier).Error; err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	if err := db.Delete(&archivedSupplier).Error; err != nil {
		t.Fatalf("archive supplier: %v", err)
	}

	product := products.Product{BusinessID: businessID, Name: "Cement 50kg", Category: "Building", Unit: "bag", Price: 45000, Barcode: "CEM50"}
	otherProduct := products.Product{BusinessID: businessID, Name: "Nails", Category: "Hardware", Unit: "kg", Price: 12000}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	if err := db.Create(&otherProduct).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}

	customer := customers.Customer{BusinessID: businessID, Name: "Jane Wanjiku", Phone: "0700", Balance: 500, CreditLimit: 5000}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatalf("create customer: %v", err)
	}

	sale := sales.Sale{
		BusinessID: businessID, CustomerID: &customer.ID, LocationID: location.ID,
		SaleType: sales.SaleTypeCash, TotalAmount: 45000, CreatedAt: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
	}
	quotationStatus := sales.QuotationSent
	quotation := sales.Sale{
		BusinessID: businessID, LocationID: location.ID, SaleType: sales.SaleTypeQuotation,
		TotalAmount: 1000, CreatedAt: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC), Status: &quotationStatus,
	}
	if err := db.Create(&sale).Error; err != nil {
		t.Fatalf("create sale: %v", err)
	}
	if err := db.Create(&quotation).Error; err != nil {
		t.Fatalf("create quotation: %v", err)
	}

	received := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	expected := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
	purchase := purchases.Purchase{
		BusinessID: businessID, LocationID: location.ID, PONumber: "PO-2026-0001",
		SupplierID: activeSupplier.ID, Status: "draft", Source: "manual", TotalAmount: 90000,
		CreatedAt: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), ExpectedAt: &expected,
	}
	receivedPurchase := purchases.Purchase{
		BusinessID: businessID, LocationID: location.ID, PONumber: "PO-2026-0002",
		SupplierID: activeSupplier.ID, Status: "received", Source: "manual", TotalAmount: 50000,
		CreatedAt: time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC), ReceivedAt: &received,
	}
	if err := db.Create(&purchase).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}
	if err := db.Create(&receivedPurchase).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}

	expense := finance.Expense{BusinessID: businessID, Category: "Rent", Description: "December", Amount: 30000, IncurredAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	oldExpense := finance.Expense{BusinessID: businessID, Category: "Rent", Description: "January", Amount: 30000, IncurredAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	if err := db.Create(&expense).Error; err != nil {
		t.Fatalf("create expense: %v", err)
	}
	if err := db.Create(&oldExpense).Error; err != nil {
		t.Fatalf("create expense: %v", err)
	}

	t.Run("products", func(t *testing.T) {
		var rows []ProductRow
		err := repo.StreamProducts(ctx, businessID, ProductFilter{Search: "cem"}, func(row ProductRow) error {
			rows = append(rows, row)
			return nil
		})
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(rows) != 1 || rows[0].Name != "Cement 50kg" {
			t.Fatalf("rows = %+v", rows)
		}
	})

	t.Run("sales filters", func(t *testing.T) {
		var rows []SaleRow
		from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
		err := repo.StreamSales(ctx, businessID, SalesFilter{
			From: &from, To: &to, CustomerID: &customer.ID, LocationID: &location.ID, SaleType: "cash",
		}, func(row SaleRow) error {
			rows = append(rows, row)
			return nil
		})
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(rows) != 1 || rows[0].CustomerName != "Jane Wanjiku" || rows[0].LocationName != "Main" {
			t.Fatalf("rows = %+v", rows)
		}
	})

	t.Run("purchase filters", func(t *testing.T) {
		var rows []PurchaseRow
		from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
		err := repo.StreamPurchases(ctx, businessID, PurchaseFilter{
			From: &from, To: &to, Status: "draft", SupplierID: &activeSupplier.ID,
			LocationID: &location.ID, PONumber: "PO-2026-0001",
		}, func(row PurchaseRow) error {
			rows = append(rows, row)
			return nil
		})
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(rows) != 1 || rows[0].PONumber != "PO-2026-0001" || rows[0].SupplierName != "Cement Supplier" {
			t.Fatalf("rows = %+v", rows)
		}
	})

	t.Run("customer search", func(t *testing.T) {
		var rows []CustomerRow
		err := repo.StreamCustomers(ctx, businessID, CustomerFilter{Search: "wanjiku"}, func(row CustomerRow) error {
			rows = append(rows, row)
			return nil
		})
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(rows) != 1 || rows[0].Name != "Jane Wanjiku" {
			t.Fatalf("rows = %+v", rows)
		}
	})

	t.Run("supplier search and archived filter", func(t *testing.T) {
		var active []SupplierRow
		if err := repo.StreamSuppliers(ctx, businessID, SupplierFilter{Search: "supplier"}, func(row SupplierRow) error {
			active = append(active, row)
			return nil
		}); err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(active) != 1 || active[0].DeletedAt != nil || active[0].QualityRating == nil {
			t.Fatalf("active rows = %+v", active)
		}

		var all []SupplierRow
		if err := repo.StreamSuppliers(ctx, businessID, SupplierFilter{IncludeArchived: true}, func(row SupplierRow) error {
			all = append(all, row)
			return nil
		}); err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(all) != 2 {
			t.Fatalf("all rows = %+v", all)
		}
	})

	t.Run("expense range", func(t *testing.T) {
		var rows []ExpenseRow
		err := repo.StreamExpenses(ctx, businessID, ExpenseFilter{
			From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			To:   time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
		}, func(row ExpenseRow) error {
			rows = append(rows, row)
			return nil
		})
		if err != nil {
			t.Fatalf("stream: %v", err)
		}
		if len(rows) != 1 || rows[0].Description != "December" {
			t.Fatalf("rows = %+v", rows)
		}
	})
}

func intPtr(value int) *int { return &value }
