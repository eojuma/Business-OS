package salestargets

import (
	"context"
	"errors"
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

const testTargetMonth = "2026-12"

func setupTargetsIntegrationDB(t *testing.T) (*gorm.DB, uuid.UUID, uuid.UUID) {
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
	schemaName := fmt.Sprintf("test_targets_%s", uuid.New().String()[:8])
	if err := admin.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	scopedURL, err := withTargetsSearchPath(testDBURL, schemaName)
	if err != nil {
		t.Fatalf("scope test database URL: %v", err)
	}
	db := database.NewPostgresFromURL(scopedURL)
	if err := migrations.Up(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	row := business.Business{ID: uuid.New(), Name: "Targets Business"}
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

func withTargetsSearchPath(dsn, schema string) (string, error) {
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

func seedTargetProduct(t *testing.T, db *gorm.DB, businessID uuid.UUID, name, category string) *products.Product {
	t.Helper()
	product := &products.Product{
		BusinessID: businessID,
		Name:       name,
		Category:   category,
		Unit:       "unit",
		Price:      2000,
		CostPrice:  500,
	}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	return product
}

func seedTargetSale(t *testing.T, db *gorm.DB, businessID, locationID uuid.UUID, total, discount int64, at time.Time, lineProducts []uuid.UUID, quantities, prices, costs, subtotals []int64) []uuid.UUID {
	t.Helper()
	saleID := uuid.New()
	if err := db.Exec(`
		INSERT INTO sales (id, business_id, location_id, sale_type, total_amount, discount,
		                   manual_discount, created_at)
		VALUES (?, ?, ?, 'cash', ?, ?, ?, ?)`,
		saleID, businessID, locationID, total, discount, discount, at,
	).Error; err != nil {
		t.Fatalf("seed sale: %v", err)
	}
	lineIDs := make([]uuid.UUID, len(lineProducts))
	for i := range lineProducts {
		lineIDs[i] = uuid.New()
		if err := db.Exec(`
			INSERT INTO sale_line_items (id, sale_id, product_id, quantity, unit_price, unit_cost,
			                            subtotal, net_amount, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			lineIDs[i], saleID, lineProducts[i], quantities[i], prices[i], costs[i],
			subtotals[i], subtotals[i], at,
		).Error; err != nil {
			t.Fatalf("seed sale line: %v", err)
		}
	}
	return lineIDs
}

func seedTargetReturn(t *testing.T, db *gorm.DB, businessID, locationID, saleLineID, productID uuid.UUID, quantity, unitPrice, unitCost, refund int64, at time.Time) {
	t.Helper()
	var saleIDText string
	if err := db.Raw(`SELECT sale_id FROM sale_line_items WHERE id = ?`, saleLineID).Scan(&saleIDText).Error; err != nil {
		t.Fatalf("find sale for return: %v", err)
	}
	saleID, err := uuid.Parse(saleIDText)
	if err != nil {
		t.Fatalf("parse sale id: %v", err)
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

func findView(t *testing.T, views []TargetView, scope string) TargetView {
	t.Helper()
	for _, view := range views {
		if view.Scope == scope {
			return view
		}
	}
	t.Fatalf("no %s target in %+v", scope, views)
	return TargetView{}
}

func TestServiceCRUDAndProgress(t *testing.T) {
	db, businessID, locationID := setupTargetsIntegrationDB(t)
	service := NewService(NewRepository(db))
	juice := seedTargetProduct(t, db, businessID, "Juice", " Beverages ")
	bread := seedTargetProduct(t, db, businessID, "Bread", "Bakery")

	saleAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	lines := seedTargetSale(t, db, businessID, locationID, 9000, 1000, saleAt,
		[]uuid.UUID{juice.ID, bread.ID},
		[]int64{2, 3}, []int64{2000, 2000}, []int64{500, 300}, []int64{4000, 6000})
	seedTargetReturn(t, db, businessID, locationID, lines[0], juice.ID, 1, 2000, 500, 1800,
		time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC))

	businessTarget, err := service.Create(CreateInput{
		BusinessID:   businessID,
		Month:        testTargetMonth,
		Scope:        ScopeBusiness,
		TargetAmount: 10000,
	})
	if err != nil {
		t.Fatalf("create business target: %v", err)
	}
	if businessTarget.Month != testTargetMonth || businessTarget.ActualAmount != 7200 ||
		businessTarget.RemainingAmount != 2800 || businessTarget.ProgressPercent != 72 ||
		businessTarget.ThresholdReached || businessTarget.Achieved ||
		businessTarget.Status != StatusInProgress || businessTarget.AlertThresholdPercent != 80 {
		t.Fatalf("business target view = %+v", businessTarget)
	}
	if _, err := service.Create(CreateInput{
		BusinessID: businessID, Month: testTargetMonth, Scope: ScopeBusiness, TargetAmount: 11000,
	}); !errors.Is(err, ErrDuplicateTarget) {
		t.Fatalf("duplicate business target err = %v", err)
	}

	threshold := 50
	productTarget, err := service.Create(CreateInput{
		BusinessID:            businessID,
		Month:                 testTargetMonth,
		Scope:                 ScopeProduct,
		ProductID:             &juice.ID,
		TargetAmount:          2000,
		AlertThresholdPercent: &threshold,
	})
	if err != nil {
		t.Fatalf("create product target: %v", err)
	}
	if productTarget.ProductID == nil || *productTarget.ProductID != juice.ID ||
		productTarget.ProductName != "Juice" || productTarget.ActualAmount != 1800 ||
		productTarget.ProgressPercent != 90 || !productTarget.ThresholdReached ||
		productTarget.Achieved || productTarget.Status != StatusThresholdReached {
		t.Fatalf("product target view = %+v", productTarget)
	}

	categoryTarget, err := service.Create(CreateInput{
		BusinessID:   businessID,
		Month:        testTargetMonth,
		Scope:        ScopeCategory,
		Category:     " beverages ",
		TargetAmount: 2000,
	})
	if err != nil {
		t.Fatalf("create category target: %v", err)
	}
	if categoryTarget.Category != "Beverages" || categoryTarget.ActualAmount != 1800 ||
		categoryTarget.Status != StatusThresholdReached {
		t.Fatalf("category target view = %+v", categoryTarget)
	}
	if _, err := service.Create(CreateInput{
		BusinessID: businessID, Month: testTargetMonth, Scope: ScopeCategory,
		Category: "BEVERAGES", TargetAmount: 2000,
	}); !errors.Is(err, ErrDuplicateTarget) {
		t.Fatalf("duplicate category target err = %v", err)
	}

	invalidInputs := []struct {
		name  string
		input CreateInput
		want  error
	}{
		{"amount", CreateInput{BusinessID: businessID, Month: testTargetMonth, Scope: ScopeBusiness, TargetAmount: 0}, ErrInvalidTargetAmount},
		{"threshold", CreateInput{BusinessID: businessID, Month: testTargetMonth, Scope: ScopeBusiness, TargetAmount: 1000, AlertThresholdPercent: func() *int { v := 101; return &v }()}, ErrInvalidThreshold},
		{"scope", CreateInput{BusinessID: businessID, Month: testTargetMonth, Scope: "branch", TargetAmount: 1000}, ErrInvalidScope},
		{"month", CreateInput{BusinessID: businessID, Month: "2026-13", Scope: ScopeBusiness, TargetAmount: 1000}, ErrInvalidMonth},
		{"product scope", CreateInput{BusinessID: businessID, Month: testTargetMonth, Scope: ScopeProduct, TargetAmount: 1000}, ErrInvalidTarget},
		{"unknown product", CreateInput{BusinessID: businessID, Month: testTargetMonth, Scope: ScopeProduct, ProductID: func() *uuid.UUID { v := uuid.New(); return &v }(), TargetAmount: 1000}, ErrInvalidProduct},
		{"unknown category", CreateInput{BusinessID: businessID, Month: testTargetMonth, Scope: ScopeCategory, Category: "Missing", TargetAmount: 1000}, ErrInvalidCategory},
	}
	for _, tt := range invalidInputs {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.Create(tt.input); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}

	views, err := service.List(businessID, testTargetMonth)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(views) != 3 {
		t.Fatalf("len(views) = %d, want 3", len(views))
	}
	if got := findView(t, views, ScopeCategory); got.Category != "Beverages" || got.ActualAmount != 1800 {
		t.Fatalf("listed category = %+v", got)
	}
	if got := findView(t, views, ScopeProduct); got.ProductName != "Juice" {
		t.Fatalf("listed product = %+v", got)
	}

	if err := db.Exec(`INSERT INTO sales_target_alerts (target_id, milestone) VALUES (?, 'threshold')`, businessTarget.ID).Error; err != nil {
		t.Fatalf("seed alert marker: %v", err)
	}
	updatedAmount := int64(9000)
	updatedThreshold := 90
	updated, err := service.Update(businessTarget.ID, businessID, UpdateInput{
		TargetAmount: &updatedAmount, AlertThresholdPercent: &updatedThreshold,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.TargetAmount != 9000 || updated.AlertThresholdPercent != 90 ||
		updated.ProgressPercent != 80 || updated.ThresholdReached || updated.Status != StatusInProgress {
		t.Fatalf("updated view = %+v", updated)
	}
	var markerCount int64
	if err := db.Table("sales_target_alerts").Where("target_id = ?", businessTarget.ID).Count(&markerCount).Error; err != nil {
		t.Fatalf("count markers: %v", err)
	}
	if markerCount != 0 {
		t.Fatalf("markers after update = %d, want 0", markerCount)
	}
	badThreshold := 0
	if _, err := service.Update(businessTarget.ID, businessID, UpdateInput{AlertThresholdPercent: &badThreshold}); !errors.Is(err, ErrInvalidThreshold) {
		t.Fatalf("bad update err = %v", err)
	}

	otherBusiness := uuid.New()
	if _, err := service.Update(businessTarget.ID, otherBusiness, UpdateInput{TargetAmount: &updatedAmount}); !errors.Is(err, ErrTargetNotFound) {
		t.Fatalf("cross-business update err = %v", err)
	}
	if err := service.Delete(businessTarget.ID, otherBusiness); !errors.Is(err, ErrTargetNotFound) {
		t.Fatalf("cross-business delete err = %v", err)
	}
	if otherViews, err := service.List(otherBusiness, testTargetMonth); err != nil || len(otherViews) != 0 {
		t.Fatalf("other business list = %+v, %v", otherViews, err)
	}
	if empty, err := service.List(businessID, "2027-01"); err != nil || len(empty) != 0 {
		t.Fatalf("next month list = %+v, %v", empty, err)
	}

	if err := service.Delete(businessTarget.ID, businessID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := service.Delete(businessTarget.ID, businessID); !errors.Is(err, ErrTargetNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
	views, err = service.List(businessID, testTargetMonth)
	if err != nil || len(views) != 2 {
		t.Fatalf("list after delete = %+v, %v", views, err)
	}
}
