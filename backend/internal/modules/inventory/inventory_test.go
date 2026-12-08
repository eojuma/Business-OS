package inventory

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
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupInventoryTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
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
	schemaName := fmt.Sprintf("test_inventory_%s", uuid.New().String()[:8])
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
	b := business.Business{ID: uuid.New(), Name: "Inventory Test Business"}
	if err := db.Create(&b).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	t.Cleanup(func() { _ = db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error })
	return db, b.ID
}

func seedInventoryProduct(t *testing.T, db *gorm.DB, businessID uuid.UUID) uuid.UUID {
	t.Helper()
	p := &products.Product{BusinessID: businessID, Name: "Cement", Unit: "bag", Price: 1000}
	if err := db.Create(p).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	return p.ID
}

func TestStockIsIsolatedPerLocation(t *testing.T) {
	db, businessID := setupInventoryTestDB(t)
	repo := NewRepository(db)
	productID := seedInventoryProduct(t, db, businessID)
	locationA, err := locations.NewRepository(db).Resolve(businessID, nil)
	if err != nil {
		t.Fatalf("resolve default: %v", err)
	}
	secondary := &locations.Location{BusinessID: businessID, Name: "Store B"}
	if err := locations.NewRepository(db).Create(secondary); err != nil {
		t.Fatalf("create second location: %v", err)
	}

	if _, err := repo.RecordMovement(&StockMovement{BusinessID: businessID, LocationID: locationA, ProductID: productID, Type: MovementRestock, Quantity: 10}, DirectionIn); err != nil {
		t.Fatalf("restock A: %v", err)
	}
	if _, err := repo.RecordMovement(&StockMovement{BusinessID: businessID, LocationID: secondary.ID, ProductID: productID, Type: MovementRestock, Quantity: 4}, DirectionIn); err != nil {
		t.Fatalf("restock B: %v", err)
	}
	a, err := repo.GetStockLevel(productID, businessID, locationA)
	if err != nil || a.Quantity != 10 {
		t.Fatalf("location A = %+v, %v", a, err)
	}
	b, err := repo.GetStockLevel(productID, businessID, secondary.ID)
	if err != nil || b.Quantity != 4 {
		t.Fatalf("location B = %+v, %v", b, err)
	}
	total, err := repo.TotalStock(businessID, nil)
	if err != nil || total != 14 {
		t.Fatalf("total = %d, %v, want 14", total, err)
	}
}

func TestTransferWritesPairedMovements(t *testing.T) {
	db, businessID := setupInventoryTestDB(t)
	repo := NewRepository(db)
	productID := seedInventoryProduct(t, db, businessID)
	from, _ := locations.NewRepository(db).Resolve(businessID, nil)
	to := &locations.Location{BusinessID: businessID, Name: "Store B"}
	if err := locations.NewRepository(db).Create(to); err != nil {
		t.Fatalf("create location: %v", err)
	}
	if _, err := repo.RecordMovement(&StockMovement{BusinessID: businessID, LocationID: from, ProductID: productID, Type: MovementRestock, Quantity: 10}, DirectionIn); err != nil {
		t.Fatalf("restock: %v", err)
	}
	transfer, err := repo.Transfer(TransferInput{BusinessID: businessID, FromLocationID: from, ToLocationID: to.ID, Items: []TransferItemInput{{ProductID: productID, Quantity: 4}}})
	if err != nil {
		t.Fatalf("transfer: %v", err)
	}
	source, _ := repo.GetStockLevel(productID, businessID, from)
	target, _ := repo.GetStockLevel(productID, businessID, to.ID)
	if source.Quantity != 6 || target.Quantity != 4 {
		t.Fatalf("levels = %d/%d, want 6/4", source.Quantity, target.Quantity)
	}
	var movements []StockMovement
	if err := db.Where("transfer_id = ?", transfer.ID).Order("quantity asc").Find(&movements).Error; err != nil {
		t.Fatalf("load movements: %v", err)
	}
	if len(movements) != 2 || movements[0].Quantity != -4 || movements[1].Quantity != 4 {
		t.Fatalf("movements = %+v", movements)
	}
}

func TestTransferInsufficientStockRollsBack(t *testing.T) {
	db, businessID := setupInventoryTestDB(t)
	repo := NewRepository(db)
	productID := seedInventoryProduct(t, db, businessID)
	from, _ := locations.NewRepository(db).Resolve(businessID, nil)
	to := &locations.Location{BusinessID: businessID, Name: "Store B"}
	if err := locations.NewRepository(db).Create(to); err != nil {
		t.Fatalf("create location: %v", err)
	}
	if _, err := repo.RecordMovement(&StockMovement{BusinessID: businessID, LocationID: from, ProductID: productID, Type: MovementRestock, Quantity: 3}, DirectionIn); err != nil {
		t.Fatalf("restock: %v", err)
	}
	if _, err := repo.Transfer(TransferInput{BusinessID: businessID, FromLocationID: from, ToLocationID: to.ID, Items: []TransferItemInput{{ProductID: productID, Quantity: 5}}}); err != ErrInsufficientStock {
		t.Fatalf("error = %v, want %v", err, ErrInsufficientStock)
	}
	source, _ := repo.GetStockLevel(productID, businessID, from)
	target, _ := repo.GetStockLevel(productID, businessID, to.ID)
	targetQty := int64(0)
	if target != nil {
		targetQty = target.Quantity
	}
	sourceQty := int64(0)
	if source != nil {
		sourceQty = source.Quantity
	}
	if sourceQty != 3 || targetQty != 0 {
		t.Fatalf("levels = %d/%d, want 3/0", sourceQty, targetQty)
	}
	var count int64
	db.Model(&StockTransfer{}).Where("business_id = ?", businessID).Count(&count)
	if count != 0 {
		t.Fatalf("transfer header count = %d, want 0", count)
	}
}
