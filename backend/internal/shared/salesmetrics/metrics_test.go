package salesmetrics

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupMetricsIntegrationDB(t *testing.T) (*gorm.DB, uuid.UUID, uuid.UUID) {
	t.Helper()
	testDBURL := os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}
	parsedURL, err := url.Parse(testDBURL)
	if err != nil || parsedURL.Hostname() == "" || parsedURL.User == nil {
		t.Fatalf("invalid TEST_DATABASE_URL: %v", err)
	}
	if strings.TrimPrefix(parsedURL.Path, "/") == "" {
		t.Fatal("invalid TEST_DATABASE_URL: database name is required")
	}

	admin := database.NewPostgresFromURL(testDBURL)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := admin.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		t.Fatalf("database not reachable: %v", err)
	}
	schemaName := fmt.Sprintf("test_metrics_%s", uuid.New().String()[:8])
	if err := admin.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	scopedURL, err := withSearchPath(testDBURL, schemaName)
	if err != nil {
		t.Fatalf("scope test database URL: %v", err)
	}
	db := database.NewPostgresFromURL(scopedURL)
	if err := migrations.Up(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	row := business.Business{ID: uuid.New(), Name: "Metrics Business"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	locationID := uuid.New()
	if err := db.Exec(
		`INSERT INTO locations (id, business_id, name, is_default, active) VALUES (?, ?, 'Main', TRUE, TRUE)`,
		locationID, row.ID,
	).Error; err != nil {
		t.Fatalf("create location: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error; err != nil {
			t.Logf("cleanup warning: %v", err)
		}
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db, row.ID, locationID
}

func withSearchPath(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return "", fmt.Errorf("TEST_DATABASE_URL must be a postgres URL")
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type testLine struct {
	id       uuid.UUID
	product  uuid.UUID
	quantity int64
	price    int64
	cost     int64
	subtotal int64
}

func seedMetricSale(t *testing.T, db *gorm.DB, businessID, locationID uuid.UUID, saleType string, total, discount int64, at time.Time, lines []testLine) []testLine {
	t.Helper()
	saleID := uuid.New()
	status := any(nil)
	if saleType == "quotation" {
		status = "draft"
	}
	if err := db.Exec(`
		INSERT INTO sales (id, business_id, location_id, sale_type, total_amount, discount,
		                   manual_discount, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		saleID, businessID, locationID, saleType, total, discount, discount, status, at,
	).Error; err != nil {
		t.Fatalf("seed sale: %v", err)
	}
	for i := range lines {
		if lines[i].id == uuid.Nil {
			lines[i].id = uuid.New()
		}
		if err := db.Exec(`
			INSERT INTO sale_line_items (id, sale_id, product_id, quantity, unit_price, unit_cost,
			                            subtotal, net_amount, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			lines[i].id, saleID, lines[i].product, lines[i].quantity, lines[i].price,
			lines[i].cost, lines[i].subtotal, lines[i].subtotal, at,
		).Error; err != nil {
			t.Fatalf("seed sale line: %v", err)
		}
	}
	return lines
}

func seedMetricReturn(t *testing.T, db *gorm.DB, businessID, locationID, saleID, saleLineID, productID uuid.UUID, quantity, unitPrice, unitCost, refund int64, at time.Time) {
	t.Helper()
	if saleID == uuid.Nil {
		var found string
		if err := db.Raw(`SELECT sale_id FROM sale_line_items WHERE id = ?`, saleLineID).Scan(&found).Error; err != nil {
			t.Fatalf("find sale for return: %v", err)
		}
		parsed, err := uuid.Parse(found)
		if err != nil {
			t.Fatalf("parse sale id: %v", err)
		}
		saleID = parsed
	}
	returnID := uuid.New()
	if err := db.Exec(`
		INSERT INTO sale_returns (id, business_id, sale_id, location_id, status, refund_method,
		                          refund_amount, cost_amount, restock, created_at)
		VALUES (?, ?, ?, ?, 'completed', 'cash', ?, ?, TRUE, ?)`,
		returnID, businessID, saleID, locationID, refund, quantity*unitCost, at,
	).Error; err != nil {
		t.Fatalf("seed return: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO sale_return_items (id, return_id, sale_line_item_id, product_id, quantity,
		                               unit_price, unit_cost, subtotal, net_amount, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.New(), returnID, saleLineID, productID, quantity, unitPrice, unitCost,
		unitPrice*quantity, refund, at,
	).Error; err != nil {
		t.Fatalf("seed return item: %v", err)
	}
}

func seedMetricProduct(t *testing.T, db *gorm.DB, businessID uuid.UUID, name, category string, cost int64) *products.Product {
	t.Helper()
	product := &products.Product{
		BusinessID: businessID,
		Name:       name,
		Category:   category,
		Unit:       "unit",
		Price:      1000,
		CostPrice:  cost,
	}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	return product
}

func TestLoadAllocatesDiscountsAndNetsReturns(t *testing.T) {
	db, businessID, locationID := setupMetricsIntegrationDB(t)
	drink := seedMetricProduct(t, db, businessID, "Juice", " Beverages ", 500)
	bread := seedMetricProduct(t, db, businessID, "Bread", "Bakery", 300)

	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	saleAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	lines := seedMetricSale(t, db, businessID, locationID, "cash", 9000, 1000, saleAt, []testLine{
		{product: drink.ID, quantity: 2, price: 2000, cost: 500, subtotal: 4000},
		{product: bread.ID, quantity: 3, price: 2000, cost: 300, subtotal: 6000},
	})

	// Quotation and out-of-period sale must not affect revenue.
	seedMetricSale(t, db, businessID, locationID, "quotation", 99999, 0, saleAt, []testLine{
		{product: drink.ID, quantity: 10, price: 10000, cost: 500, subtotal: 100000},
	})
	seedMetricSale(t, db, businessID, locationID, "cash", 5000, 0,
		time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), []testLine{
			{product: drink.ID, quantity: 1, price: 5000, cost: 500, subtotal: 5000},
		})

	// Refund includes the sale-level discount allocated to the returned line.
	seedMetricReturn(t, db, businessID, locationID, uuid.Nil, lines[0].id, drink.ID, 1, 2000, 500, 1800,
		time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))

	snapshot, err := Load(db, businessID, monthStart, monthStart.AddDate(0, 1, 0), nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if snapshot.BusinessRevenue != 7200 {
		t.Fatalf("business revenue = %d, want 7200", snapshot.BusinessRevenue)
	}
	if snapshot.SalesCount != 1 {
		t.Fatalf("sales count = %d, want 1", snapshot.SalesCount)
	}

	gotDrink := snapshot.ByProduct[drink.ID]
	if gotDrink.ProductName != "Juice" || gotDrink.Quantity != 1 || gotDrink.Revenue != 1800 || gotDrink.Cost != 500 {
		t.Fatalf("drink metric = %+v", gotDrink)
	}
	if gotDrink.Profit() != 1300 {
		t.Fatalf("drink profit = %d, want 1300", gotDrink.Profit())
	}
	gotBread := snapshot.ByProduct[bread.ID]
	if gotBread.ProductName != "Bread" || gotBread.Quantity != 3 || gotBread.Revenue != 5400 || gotBread.Cost != 900 {
		t.Fatalf("bread metric = %+v", gotBread)
	}
	if snapshot.ByCategory["beverages"] != 1800 || snapshot.ByCategory["bakery"] != 5400 {
		t.Fatalf("category metrics = %+v", snapshot.ByCategory)
	}
}

func TestLoadLocationFilter(t *testing.T) {
	db, businessID, mainLocation := setupMetricsIntegrationDB(t)
	secondLocation := uuid.New()
	if err := db.Exec(
		`INSERT INTO locations (id, business_id, name, is_default, active) VALUES (?, ?, 'Branch', FALSE, TRUE)`,
		secondLocation, businessID,
	).Error; err != nil {
		t.Fatalf("create second location: %v", err)
	}
	product := seedMetricProduct(t, db, businessID, "Soap", "Home", 200)
	at := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	seedMetricSale(t, db, businessID, mainLocation, "cash", 3000, 0, at, []testLine{
		{product: product.ID, quantity: 1, price: 3000, cost: 200, subtotal: 3000},
	})
	seedMetricSale(t, db, businessID, secondLocation, "cash", 5000, 0, at, []testLine{
		{product: product.ID, quantity: 2, price: 2500, cost: 200, subtotal: 5000},
	})
	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := monthStart.AddDate(0, 1, 0)

	all, err := Load(db, businessID, monthStart, to, nil)
	if err != nil {
		t.Fatalf("Load all: %v", err)
	}
	if all.BusinessRevenue != 8000 || all.ByProduct[product.ID].Revenue != 8000 {
		t.Fatalf("all snapshot = %+v", all)
	}
	filtered, err := Load(db, businessID, monthStart, to, &secondLocation)
	if err != nil {
		t.Fatalf("Load branch: %v", err)
	}
	if filtered.BusinessRevenue != 5000 || filtered.ByProduct[product.ID].Revenue != 5000 {
		t.Fatalf("filtered snapshot = %+v", filtered)
	}
}
