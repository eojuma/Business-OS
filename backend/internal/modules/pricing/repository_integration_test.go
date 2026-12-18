package pricing

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupPricingIntegrationDB(t *testing.T) (*gorm.DB, uuid.UUID) {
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

	schemaName := fmt.Sprintf("test_pricing_%s", uuid.New().String()[:8])
	if err := admin.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("create test schema: %v", err)
	}

	// Put search_path in the DSN so every pooled connection uses the
	// disposable schema. A session-level SET only sticks to one connection,
	// and the concurrency tests open several.
	scopedURL, err := withSearchPath(testDBURL, schemaName)
	if err != nil {
		t.Fatalf("scope test database URL: %v", err)
	}
	db := database.NewPostgresFromURL(scopedURL)
	var current string
	if err := db.Raw("SELECT current_schema()").Scan(&current).Error; err != nil {
		t.Fatalf("read current schema: %v", err)
	}
	if current != schemaName {
		t.Fatalf("current_schema = %q, want %q", current, schemaName)
	}
	if err := migrations.Up(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	row := business.Business{ID: uuid.New(), Name: "Pricing Business"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error; err != nil {
			t.Logf("cleanup warning: %v", err)
		}
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db, row.ID
}

// withSearchPath sets search_path on a URL-style PostgreSQL DSN. pgx honors
// the connection parameter for every pooled connection.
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

func TestRepositoryPricingConfigurationAndQuoteContext(t *testing.T) {
	db, businessID := setupPricingIntegrationDB(t)
	ctx := context.Background()
	repo := NewRepository(db)
	otherBusiness := uuid.New()

	product := &products.Product{BusinessID: businessID, Name: "Cement", Unit: "bag", Price: 1000, Category: testBuildingCategory}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	productID := product.ID

	exists, err := repo.ProductExists(ctx, businessID, productID)
	if err != nil || !exists {
		t.Fatalf("ProductExists own = %v, %v", exists, err)
	}
	exists, err = repo.ProductExists(ctx, otherBusiness, productID)
	if err != nil || exists {
		t.Fatalf("ProductExists other = %v, %v", exists, err)
	}

	rule := &Rule{
		BusinessID: businessID, Name: "Cement 10+", Scope: ScopeProduct, ProductID: &productID,
		MinQuantity: 10, DiscountType: DiscountPercent, Value: 1000, Priority: 2, Active: true,
	}
	if err := repo.CreateRule(ctx, rule); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	if _, err := repo.FindRule(ctx, otherBusiness, rule.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("other business FindRule err = %v", err)
	}
	rules, err := repo.ListRules(ctx, businessID)
	if err != nil || len(rules) != 1 || rules[0].ID != rule.ID {
		t.Fatalf("ListRules = %+v, %v", rules, err)
	}
	rule.Active = false
	rule.Name = "Updated"
	if err := repo.SaveRule(ctx, rule); err != nil {
		t.Fatalf("SaveRule: %v", err)
	}
	storedRule, err := repo.FindRule(ctx, businessID, rule.ID)
	if err != nil || storedRule.Active || storedRule.Name != "Updated" {
		t.Fatalf("stored rule = %+v, %v", storedRule, err)
	}
	activeRule := &Rule{
		BusinessID: businessID, Name: "Category 2+", Scope: ScopeCategory, Category: testBuildingCategory,
		MinQuantity: 2, DiscountType: DiscountFixed, Value: 250, Active: true,
	}
	if err := repo.CreateRule(ctx, activeRule); err != nil {
		t.Fatalf("CreateRule active: %v", err)
	}

	promo := &PromoCode{
		BusinessID: businessID, Code: testPromoCode, DiscountType: DiscountPercent, Value: 1000,
		MaxUses: 5, Active: true,
	}
	if err := repo.CreatePromoCode(ctx, promo); err != nil {
		t.Fatalf("CreatePromoCode: %v", err)
	}
	found, err := repo.FindPromoByCode(ctx, businessID, "save10")
	if err != nil || found.ID != promo.ID {
		t.Fatalf("FindPromoByCode lower = %+v, %v", found, err)
	}
	if _, err := repo.FindPromoByCode(ctx, otherBusiness, testPromoCode); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-business promo err = %v", err)
	}
	dupe := &PromoCode{BusinessID: businessID, Code: "save10", DiscountType: DiscountFixed, Value: 10, Active: true}
	if err := repo.CreatePromoCode(ctx, dupe); !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("duplicate promo err = %v, want ErrDuplicatedKey", err)
	}
	promo.Description = "Launch"
	promo.Active = false
	if err := repo.SavePromoCode(ctx, promo); err != nil {
		t.Fatalf("SavePromoCode: %v", err)
	}
	storedPromo, err := repo.FindPromoCode(ctx, businessID, promo.ID)
	if err != nil || storedPromo.Description != "Launch" || storedPromo.Active {
		t.Fatalf("stored promo = %+v, %v", storedPromo, err)
	}

	settings, err := repo.GetLoyaltySettings(ctx, businessID)
	if err != nil || settings.Enabled || settings.PointValueCents != 100 {
		t.Fatalf("default settings = %+v, %v", settings, err)
	}
	settings.Enabled = true
	settings.EarnPointsPer100 = 2
	settings.PointValueCents = 50
	settings.MinRedeemPoints = 10
	settings.MaxRedeemPercent = 40
	if err := repo.SaveLoyaltySettings(ctx, &settings); err != nil {
		t.Fatalf("SaveLoyaltySettings: %v", err)
	}
	settings.MaxRedeemPercent = 60
	if err := repo.SaveLoyaltySettings(ctx, &settings); err != nil {
		t.Fatalf("SaveLoyaltySettings upsert: %v", err)
	}
	storedSettings, err := repo.GetLoyaltySettings(ctx, businessID)
	if err != nil || storedSettings.MaxRedeemPercent != 60 || storedSettings.PointValueCents != 50 {
		t.Fatalf("stored settings = %+v, %v", storedSettings, err)
	}

	customer := &customers.Customer{BusinessID: businessID, Name: "Loyal Customer"}
	if err := db.Create(customer).Error; err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	account := &LoyaltyAccount{BusinessID: businessID, CustomerID: customer.ID, PointsBalance: 42}
	if err := db.Create(account).Error; err != nil {
		t.Fatalf("seed loyalty account: %v", err)
	}
	// Reactivate promo for context loading.
	promo.Active = true
	if err := repo.SavePromoCode(ctx, promo); err != nil {
		t.Fatalf("reactivate promo: %v", err)
	}

	loaded, err := repo.LoadQuoteContext(ctx, businessID, " save10 ", &customer.ID)
	if err != nil {
		t.Fatalf("LoadQuoteContext: %v", err)
	}
	if len(loaded.Rules) != 1 || loaded.Rules[0].ID != activeRule.ID {
		t.Fatalf("loaded rules = %+v, want only active rule", loaded.Rules)
	}
	if loaded.Promo == nil || loaded.Promo.ID != promo.ID {
		t.Fatalf("loaded promo = %+v", loaded.Promo)
	}
	if !loaded.Loyalty.Enabled || loaded.Loyalty.MaxRedeemPercent != 60 || loaded.PointsBalance != 42 {
		t.Fatalf("loaded loyalty = %+v balance=%d", loaded.Loyalty, loaded.PointsBalance)
	}
}

func TestRepositoryCommitTxPromoAndLoyaltyAtomic(t *testing.T) {
	db, businessID := setupPricingIntegrationDB(t)
	ctx := context.Background()
	repo := NewRepository(db)

	customer := &customers.Customer{BusinessID: businessID, Name: "Points Customer"}
	if err := db.Create(customer).Error; err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	promo := &PromoCode{
		BusinessID: businessID, Code: "USEME", DiscountType: FixedDiscountForTest(),
		Value: 500, MaxUses: 2, Active: true,
	}
	if err := repo.CreatePromoCode(ctx, promo); err != nil {
		t.Fatalf("create promo: %v", err)
	}
	if err := db.Create(&LoyaltyAccount{BusinessID: businessID, CustomerID: customer.ID, PointsBalance: 100}).Error; err != nil {
		t.Fatalf("seed account: %v", err)
	}

	first := &CommitInput{
		BusinessID: businessID, CustomerID: &customer.ID, SaleID: uuid.Nil,
		PromoID: &promo.ID, PromoCode: promo.Code,
		LoyaltyPointsRedeemed: 30, LoyaltyPointsEarned: 20, TotalAmount: 5000,
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return repo.CommitTx(tx, first) }); err != nil {
		t.Fatalf("first CommitTx: %v", err)
	}
	storedPromo, _ := repo.FindPromoCode(ctx, businessID, promo.ID)
	if storedPromo.UsedCount != 1 {
		t.Fatalf("used_count = %d, want 1", storedPromo.UsedCount)
	}
	var account LoyaltyAccount
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).First(&account).Error; err != nil {
		t.Fatalf("load account: %v", err)
	}
	if account.PointsBalance != 90 {
		t.Fatalf("balance = %d, want 90", account.PointsBalance)
	}
	var ledger []LoyaltyTransaction
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).Find(&ledger).Error; err != nil {
		t.Fatalf("load ledger: %v", err)
	}
	if len(ledger) != 2 {
		t.Fatalf("ledger rows = %d, want 2: %+v", len(ledger), ledger)
	}
	byKind := map[string]LoyaltyTransaction{}
	for _, row := range ledger {
		byKind[row.Kind] = row
	}
	if redeem := byKind["redeem"]; redeem.Points != -30 || redeem.BalanceAfter != 70 || redeem.SaleID != nil {
		t.Fatalf("redeem ledger = %+v", redeem)
	}
	if earn := byKind["earn"]; earn.Points != 20 || earn.BalanceAfter != 90 || earn.SaleID != nil {
		t.Fatalf("earn ledger = %+v", earn)
	}

	// Insufficient points must roll back the promo usage increment too.
	second := &CommitInput{
		BusinessID: businessID, CustomerID: &customer.ID,
		PromoID: &promo.ID, LoyaltyPointsRedeemed: 1000,
	}
	err := db.Transaction(func(tx *gorm.DB) error { return repo.CommitTx(tx, second) })
	if !errors.Is(err, ErrInsufficientLoyaltyPoints) {
		t.Fatalf("insufficient points err = %v, want ErrInsufficientLoyaltyPoints", err)
	}
	storedPromo, _ = repo.FindPromoCode(ctx, businessID, promo.ID)
	if storedPromo.UsedCount != 1 {
		t.Fatalf("used_count after rollback = %d, want 1", storedPromo.UsedCount)
	}
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).First(&account).Error; err != nil {
		t.Fatalf("reload account: %v", err)
	}
	if account.PointsBalance != 90 {
		t.Fatalf("balance after rollback = %d, want 90", account.PointsBalance)
	}
	var ledgerCount int64
	db.Model(&LoyaltyTransaction{}).Where("business_id = ? AND customer_id = ?", businessID, customer.ID).Count(&ledgerCount)
	if ledgerCount != 2 {
		t.Fatalf("ledger rows after rollback = %d, want 2", ledgerCount)
	}

	// Cross-business promo IDs cannot be applied.
	wrongBusiness := &CommitInput{BusinessID: uuid.New(), PromoID: &promo.ID}
	err = db.Transaction(func(tx *gorm.DB) error { return repo.CommitTx(tx, wrongBusiness) })
	if !errors.Is(err, ErrPromoExhausted) {
		t.Fatalf("cross-business promo err = %v, want ErrPromoExhausted", err)
	}
}

func TestRepositoryCommitTxConcurrencyForLastPromoAndPoints(t *testing.T) {
	db, businessID := setupPricingIntegrationDB(t)
	ctx := context.Background()
	repo := NewRepository(db)

	promo := &PromoCode{
		BusinessID: businessID, Code: "LASTONE", DiscountType: FixedDiscountForTest(),
		Value: 100, MaxUses: 1, Active: true,
	}
	if err := repo.CreatePromoCode(ctx, promo); err != nil {
		t.Fatalf("create promo: %v", err)
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- db.Transaction(func(tx *gorm.DB) error {
				return repo.CommitTx(tx, &CommitInput{BusinessID: businessID, PromoID: &promo.ID})
			})
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	var successes, exhausted int
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrPromoExhausted):
			exhausted++
		default:
			t.Fatalf("unexpected promo concurrency err: %v", err)
		}
	}
	if successes != 1 || exhausted != 1 {
		t.Fatalf("promo concurrency successes=%d exhausted=%d, want 1/1", successes, exhausted)
	}
	storedPromo, _ := repo.FindPromoCode(ctx, businessID, promo.ID)
	if storedPromo.UsedCount != 1 {
		t.Fatalf("used_count = %d, want 1", storedPromo.UsedCount)
	}

	customer := &customers.Customer{BusinessID: businessID, Name: "Race Customer"}
	if err := db.Create(customer).Error; err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	if err := db.Create(&LoyaltyAccount{BusinessID: businessID, CustomerID: customer.ID, PointsBalance: 10}).Error; err != nil {
		t.Fatalf("seed account: %v", err)
	}
	start = make(chan struct{})
	errs = make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- db.Transaction(func(tx *gorm.DB) error {
				return repo.CommitTx(tx, &CommitInput{
					BusinessID: businessID, CustomerID: &customer.ID, LoyaltyPointsRedeemed: 10,
				})
			})
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	successes, insufficient := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrInsufficientLoyaltyPoints):
			insufficient++
		default:
			t.Fatalf("unexpected points concurrency err: %v", err)
		}
	}
	if successes != 1 || insufficient != 1 {
		t.Fatalf("points concurrency successes=%d insufficient=%d, want 1/1", successes, insufficient)
	}
	var account LoyaltyAccount
	db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).First(&account)
	if account.PointsBalance != 0 {
		t.Fatalf("balance = %d, want 0", account.PointsBalance)
	}
}

func TestRepositoryCommitTxComputesEarnFromSettings(t *testing.T) {
	db, businessID := setupPricingIntegrationDB(t)
	ctx := context.Background()
	repo := NewRepository(db)
	customer := &customers.Customer{BusinessID: businessID, Name: "Convert Customer"}
	if err := db.Create(customer).Error; err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	settings := &LoyaltySettings{
		BusinessID: businessID, Enabled: true, EarnPointsPer100: 2,
		PointValueCents: 100, MinRedeemPoints: 100, MaxRedeemPercent: 50,
	}
	if err := repo.SaveLoyaltySettings(ctx, settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	input := &CommitInput{
		BusinessID: businessID, CustomerID: &customer.ID,
		SaleID: uuid.Nil, TotalAmount: 5000, ComputeEarn: true,
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return repo.CommitTx(tx, input) }); err != nil {
		t.Fatalf("CommitTx compute earn: %v", err)
	}
	if input.LoyaltyPointsEarned != 1 {
		t.Fatalf("computed earned = %d, want floor(5000*2/10000)=1", input.LoyaltyPointsEarned)
	}
	var account LoyaltyAccount
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).First(&account).Error; err != nil {
		t.Fatalf("load account: %v", err)
	}
	if account.PointsBalance != 1 {
		t.Fatalf("balance = %d, want 1", account.PointsBalance)
	}
}

// FixedDiscountForTest keeps promo literals readable in integration tests.
func FixedDiscountForTest() DiscountType { return DiscountFixed }
