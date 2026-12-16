package search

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
	"github.com/businessos/backend/internal/modules/invoices"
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

func setupTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
	t.Helper()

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
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		t.Fatalf("database not reachable: %v", err)
	}

	if err := migrations.Up(db); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	schemaName := fmt.Sprintf("test_%s", uuid.New().String()[:8])
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("failed to create test schema: %v", err)
	}

	db = db.Session(&gorm.Session{NewDB: true})
	if err := db.Exec(fmt.Sprintf("SET search_path TO %s", schemaName)).Error; err != nil {
		t.Fatalf("failed to set search_path: %v", err)
	}
	if err := migrations.Up(db); err != nil {
		t.Fatalf("failed to run migrations in test schema: %v", err)
	}

	testBusiness := business.Business{ID: uuid.New(), Name: "Test Business"}
	if err := db.Create(&testBusiness).Error; err != nil {
		t.Fatalf("failed to create test business: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error; err != nil {
			t.Logf("cleanup warning: failed to drop test schema %s: %v", schemaName, err)
		}
	})

	return db, testBusiness.ID
}

type fixtures struct {
	productID  uuid.UUID
	customerID uuid.UUID
	supplierID uuid.UUID
	saleID     uuid.UUID
	purchaseID uuid.UUID
}

func seedFixtures(t *testing.T, db *gorm.DB, businessID uuid.UUID, prefix string) fixtures {
	t.Helper()

	location := locations.Location{
		BusinessID: businessID,
		Name:       prefix + " Main store",
		Code:       strings.ToUpper(strings.ReplaceAll(prefix, " ", "-")),
		Active:     true,
		IsDefault:  true,
	}
	if err := db.Create(&location).Error; err != nil {
		t.Fatalf("create location: %v", err)
	}

	product := products.Product{
		BusinessID: businessID,
		Name:       prefix + " Acme Cement",
		Category:   "Building",
		Unit:       "bag",
		Price:      1000,
		SKU:        prefix + "-CEM-50",
		Barcode:    prefix + "-BARCODE",
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}

	customer := customers.Customer{
		BusinessID: businessID,
		Name:       prefix + " Acme Customer",
		Phone:      "0700000000",
		Email:      strings.ToLower(strings.ReplaceAll(prefix, " ", "")) + "@example.com",
	}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatalf("create customer: %v", err)
	}

	supplier := suppliers.Supplier{
		BusinessID: businessID,
		Name:       prefix + " Acme Supplier",
		Phone:      "0711111111",
	}
	if err := db.Create(&supplier).Error; err != nil {
		t.Fatalf("create supplier: %v", err)
	}

	now := time.Now().UTC()
	sale := sales.Sale{
		BusinessID:  businessID,
		CustomerID:  &customer.ID,
		LocationID:  location.ID,
		SaleType:    sales.SaleTypeCash,
		TotalAmount: 1000,
	}
	if err := db.Create(&sale).Error; err != nil {
		t.Fatalf("create sale: %v", err)
	}
	invoice := invoices.Invoice{
		BusinessID:    businessID,
		SaleID:        sale.ID,
		InvoiceNumber: prefix + "-INV-2026-0001",
		CustomerID:    &customer.ID,
		Status:        invoices.StatusUnpaid,
		IssueDate:     now,
		DueDate:       now.AddDate(0, 0, 30),
		Subtotal:      1000,
		TotalAmount:   1000,
	}
	if err := db.Create(&invoice).Error; err != nil {
		t.Fatalf("create invoice: %v", err)
	}

	purchase := purchases.Purchase{
		BusinessID:  businessID,
		LocationID:  location.ID,
		PONumber:    prefix + "-PO-2026-0042",
		SupplierID:  supplier.ID,
		Status:      "draft",
		Source:      "manual",
		TotalAmount: 500,
	}
	if err := db.Create(&purchase).Error; err != nil {
		t.Fatalf("create purchase: %v", err)
	}

	return fixtures{
		productID:  product.ID,
		customerID: customer.ID,
		supplierID: supplier.ID,
		saleID:     sale.ID,
		purchaseID: purchase.ID,
	}
}

func TestRepositorySearchScopesEveryEntityToTheBusiness(t *testing.T) {
	db, businessID := setupTestDB(t)
	current := seedFixtures(t, db, businessID, "Current")

	otherBusiness := business.Business{ID: uuid.New(), Name: "Other Business"}
	if err := db.Create(&otherBusiness).Error; err != nil {
		t.Fatalf("create other business: %v", err)
	}
	other := seedFixtures(t, db, otherBusiness.ID, "Other")

	repo := NewRepository(db)
	candidates, err := repo.Search(context.Background(), businessID, "acme", []EntityType{
		EntityProduct, EntityCustomer, EntitySupplier, EntitySale, EntityPurchase,
	}, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 5 {
		t.Fatalf("candidates = %d, want 5: %+v", len(candidates), candidates)
	}

	allowed := map[uuid.UUID]bool{
		current.productID:  true,
		current.customerID: true,
		current.supplierID: true,
		current.saleID:     true,
		current.purchaseID: true,
	}
	blocked := map[uuid.UUID]bool{
		other.productID:  true,
		other.customerID: true,
		other.supplierID: true,
		other.saleID:     true,
		other.purchaseID: true,
	}
	for _, candidate := range candidates {
		if !allowed[candidate.ID] {
			t.Fatalf("candidate %+v is not in the current business", candidate)
		}
		if blocked[candidate.ID] {
			t.Fatalf("candidate %+v leaked from another business", candidate)
		}
	}
}

func TestRepositorySearchFindsPONumberAndInvoiceNumber(t *testing.T) {
	db, businessID := setupTestDB(t)
	seedFixtures(t, db, businessID, "Current")
	repo := NewRepository(db)

	purchases, err := repo.Search(context.Background(), businessID, "PO-2026-0042", []EntityType{EntityPurchase}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(purchases) != 1 || purchases[0].Title != "Current-PO-2026-0042" {
		t.Fatalf("purchase results = %+v", purchases)
	}

	salesResults, err := repo.Search(context.Background(), businessID, "INV-2026-0001", []EntityType{EntitySale}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(salesResults) != 1 || salesResults[0].InvoiceID == nil {
		t.Fatalf("sale results = %+v", salesResults)
	}
}

func TestRepositorySearchExcludesArchivedSuppliers(t *testing.T) {
	db, businessID := setupTestDB(t)
	supplier := suppliers.Supplier{BusinessID: businessID, Name: "Acme Archived Supplier"}
	if err := db.Create(&supplier).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&supplier).Error; err != nil {
		t.Fatal(err)
	}

	results, err := NewRepository(db).Search(context.Background(), businessID, "acme", []EntityType{EntitySupplier}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("archived supplier returned: %+v", results)
	}
}

func TestRepositorySearchTreatsWildcardsAsLiterals(t *testing.T) {
	db, businessID := setupTestDB(t)
	seedFixtures(t, db, businessID, "Current")
	repo := NewRepository(db)

	if results, err := repo.Search(context.Background(), businessID, "%", []EntityType{EntityProduct}, 10); err != nil {
		t.Fatal(err)
	} else if len(results) != 0 {
		t.Fatalf("wildcard query returned %d rows", len(results))
	}

	if results, err := repo.Search(context.Background(), businessID, "_", []EntityType{EntityProduct}, 10); err != nil {
		t.Fatal(err)
	} else if len(results) != 0 {
		t.Fatalf("underscore query returned %d rows", len(results))
	}
}
