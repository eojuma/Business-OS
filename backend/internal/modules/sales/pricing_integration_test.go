package sales

import (
	"errors"
	"testing"

	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/modules/products"
	"gorm.io/gorm"
)

const promoCodeForTest = "SAVE10"

func TestServiceCreateSaleAppliesPricingAndCommitsLoyaltyAtomically(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	product := &products.Product{
		BusinessID: businessID, Name: testProductName, Unit: "bag", Price: 1000, Category: "Building",
	}
	customer := &customers.Customer{BusinessID: businessID, Name: "Loyal Customer", CreditLimit: 1_000_000}
	for _, row := range []any{product, customer} {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}

	pricingRepo := pricing.NewRepository(db)
	ctx := t.Context()
	if err := pricingRepo.CreateRule(ctx, &pricing.Rule{
		BusinessID: businessID, Name: "Building 2+", Scope: pricing.ScopeCategory,
		Category: "Building", MinQuantity: 2, DiscountType: pricing.DiscountPercent,
		Value: 1000, Active: true,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	promo := &pricing.PromoCode{
		BusinessID: businessID, Code: promoCodeForTest, DiscountType: pricing.DiscountFixed,
		Value: 300, MaxUses: 5, Active: true,
	}
	if err := pricingRepo.CreatePromoCode(ctx, promo); err != nil {
		t.Fatalf("create promo: %v", err)
	}
	if err := pricingRepo.SaveLoyaltySettings(ctx, &pricing.LoyaltySettings{
		BusinessID: businessID, Enabled: true, EarnPointsPer100: 100,
		PointValueCents: 100, MinRedeemPoints: 10, MaxRedeemPercent: 50,
	}); err != nil {
		t.Fatalf("save loyalty settings: %v", err)
	}
	if err := db.Create(&pricing.LoyaltyAccount{
		BusinessID: businessID, CustomerID: customer.ID, PointsBalance: 20,
	}).Error; err != nil {
		t.Fatalf("seed loyalty account: %v", err)
	}

	svc := NewService(
		NewRepository(db),
		noopInventory{},
		products.NewRepository(db),
		noopCustomerCharger{},
		nil,
		nil,
		pricing.NewService(pricingRepo),
	)
	input := CreateSaleInput{
		BusinessID:    businessID,
		CustomerID:    &customer.ID,
		SaleType:      SaleTypeCash,
		Discount:      100,
		PromoCode:     " save10 ",
		LoyaltyPoints: 15,
		Items:         []SaleItemInput{{ProductID: product.ID, Quantity: 2}},
	}
	quote, err := svc.Preview(input)
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	if !quote.Valid() {
		t.Fatalf("preview messages = %v", quote.Messages)
	}

	sale, err := svc.CreateSale(input)
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if sale.TotalAmount != quote.Total || sale.Discount != quote.Discount || sale.TotalAmount != 500 {
		t.Fatalf("sale total/discount = %d/%d, quote = %d/%d", sale.TotalAmount, sale.Discount, quote.Total, quote.Discount)
	}
	if sale.RuleDiscount != 200 || sale.PromoDiscount != 300 || sale.LoyaltyDiscount != 900 || sale.ManualDiscount != 100 {
		t.Fatalf("sale breakdown = %+v", sale)
	}
	if sale.LoyaltyPointsRedeemed != 9 || sale.LoyaltyPointsEarned != 5 || sale.PromoCode != promoCodeForTest {
		t.Fatalf("sale points/promo = %+v", sale)
	}
	if len(sale.LineItems) != 1 || sale.LineItems[0].DiscountAmount != 200 || sale.LineItems[0].DiscountRuleName != "Building 2+" {
		t.Fatalf("line snapshot = %+v", sale.LineItems)
	}

	persisted, err := NewRepository(db).FindByID(sale.ID, businessID)
	if err != nil {
		t.Fatalf("reload sale: %v", err)
	}
	if persisted.TotalAmount != 500 || persisted.LoyaltyPointsEarned != 5 || persisted.LoyaltyPointsRedeemed != 9 {
		t.Fatalf("persisted sale = %+v", persisted)
	}
	storedPromo, err := pricingRepo.FindPromoCode(ctx, businessID, promo.ID)
	if err != nil || storedPromo.UsedCount != 1 {
		t.Fatalf("promo used_count = %+v, err=%v", storedPromo, err)
	}
	var account pricing.LoyaltyAccount
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).First(&account).Error; err != nil {
		t.Fatalf("load loyalty account: %v", err)
	}
	if account.PointsBalance != 16 {
		t.Fatalf("points balance = %d, want 20-9+5=16", account.PointsBalance)
	}
	var ledger []pricing.LoyaltyTransaction
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).Find(&ledger).Error; err != nil {
		t.Fatalf("load ledger: %v", err)
	}
	if len(ledger) != 2 {
		t.Fatalf("ledger rows = %d, want 2", len(ledger))
	}
	for _, row := range ledger {
		if row.SaleID == nil || *row.SaleID != sale.ID {
			t.Fatalf("ledger sale_id = %v, want %s", row.SaleID, sale.ID)
		}
	}
}

func TestRepositoryCreateSaleRollsBackWhenCommitHookFails(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	product := &products.Product{BusinessID: businessID, Name: "Rollback Product", Unit: "unit", Price: 1000}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	sale := &Sale{BusinessID: businessID, SaleType: SaleTypeCash, TotalAmount: 1000}
	items := []SaleLineItem{{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, Subtotal: 1000}}
	hookErr := errors.New("pricing commit failed")
	err := NewRepository(db).CreateSale(sale, items, noopInventory{}, noopCustomerCharger{}, func(*gorm.DB, *Sale) error {
		return hookErr
	})
	if !errors.Is(err, hookErr) {
		t.Fatalf("err = %v, want hook error", err)
	}
	var saleCount, lineCount, invoiceCount int64
	if err := db.Model(&Sale{}).Where("business_id = ?", businessID).Count(&saleCount).Error; err != nil {
		t.Fatalf("count sales: %v", err)
	}
	if err := db.Model(&SaleLineItem{}).Where("product_id = ?", product.ID).Count(&lineCount).Error; err != nil {
		t.Fatalf("count lines: %v", err)
	}
	if err := db.Table("invoices").Where("business_id = ?", businessID).Count(&invoiceCount).Error; err != nil {
		t.Fatalf("count invoices: %v", err)
	}
	if saleCount != 0 || lineCount != 0 || invoiceCount != 0 {
		t.Fatalf("rollback left sales=%d lines=%d invoices=%d", saleCount, lineCount, invoiceCount)
	}
}

func TestServiceConvertQuotationAccruesLoyaltyOnce(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	product := &products.Product{BusinessID: businessID, Name: "Quote Product", Unit: "unit", Price: 1000}
	customer := &customers.Customer{BusinessID: businessID, Name: "Convert Customer", CreditLimit: 1_000_000}
	for _, row := range []any{product, customer} {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}
	pricingRepo := pricing.NewRepository(db)
	if err := pricingRepo.SaveLoyaltySettings(t.Context(), &pricing.LoyaltySettings{
		BusinessID: businessID, Enabled: true, EarnPointsPer100: 100,
		PointValueCents: 100, MinRedeemPoints: 10, MaxRedeemPercent: 50,
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	svc := NewService(
		NewRepository(db),
		noopInventory{},
		products.NewRepository(db),
		noopCustomerCharger{},
		nil,
		nil,
		pricing.NewService(pricingRepo),
	)
	quotation, err := svc.CreateSale(CreateSaleInput{
		BusinessID: businessID,
		CustomerID: &customer.ID,
		SaleType:   SaleTypeQuotation,
		Items:      []SaleItemInput{{ProductID: product.ID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("create quotation: %v", err)
	}
	if quotation.LoyaltyPointsEarned != 0 {
		t.Fatalf("quotation earned = %d, want 0", quotation.LoyaltyPointsEarned)
	}
	child, err := svc.ConvertQuotation(quotation.ID, businessID, ConvertInput{SaleType: SaleTypeCredit})
	if err != nil {
		t.Fatalf("convert quotation: %v", err)
	}
	if child.LoyaltyPointsEarned != 10 || child.TotalAmount != 1000 {
		t.Fatalf("converted child = %+v, want earned 10 total 1000", child)
	}
	persisted, err := NewRepository(db).FindByID(child.ID, businessID)
	if err != nil {
		t.Fatalf("reload child: %v", err)
	}
	if persisted.LoyaltyPointsEarned != 10 {
		t.Fatalf("persisted earned = %d, want 10", persisted.LoyaltyPointsEarned)
	}
	if _, err := svc.ConvertQuotation(quotation.ID, businessID, ConvertInput{SaleType: SaleTypeCredit}); !errors.Is(err, ErrAlreadyConverted) {
		t.Fatalf("second convert err = %v, want ErrAlreadyConverted", err)
	}
	var account pricing.LoyaltyAccount
	if err := db.Where("business_id = ? AND customer_id = ?", businessID, customer.ID).First(&account).Error; err != nil {
		t.Fatalf("load account: %v", err)
	}
	if account.PointsBalance != 10 {
		t.Fatalf("balance = %d, want 10 accrued once", account.PointsBalance)
	}
	var ledgerCount int64
	if err := db.Model(&pricing.LoyaltyTransaction{}).
		Where("business_id = ? AND customer_id = ?", businessID, customer.ID).
		Count(&ledgerCount).Error; err != nil {
		t.Fatalf("count ledger: %v", err)
	}
	if ledgerCount != 1 {
		t.Fatalf("ledger rows = %d, want 1", ledgerCount)
	}
}

func TestServiceCreateSaleRequiresCustomerForLoyalty(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	product := &products.Product{BusinessID: businessID, Name: "Cash Product", Unit: "unit", Price: 1000}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	pricingRepo := pricing.NewRepository(db)
	if err := pricingRepo.SaveLoyaltySettings(t.Context(), &pricing.LoyaltySettings{
		BusinessID: businessID, Enabled: true, EarnPointsPer100: 100,
		PointValueCents: 100, MinRedeemPoints: 10, MaxRedeemPercent: 50,
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	svc := NewService(
		NewRepository(db),
		noopInventory{},
		products.NewRepository(db),
		noopCustomerCharger{},
		nil,
		nil,
		pricing.NewService(pricingRepo),
	)
	_, err := svc.CreateSale(CreateSaleInput{
		BusinessID:    businessID,
		SaleType:      SaleTypeCash,
		LoyaltyPoints: 10,
		Items:         []SaleItemInput{{ProductID: product.ID, Quantity: 1}},
	})
	var pricingErr *PricingError
	if !errors.As(err, &pricingErr) {
		t.Fatalf("err = %v, want PricingError for walk-in loyalty", err)
	}
	var saleCount int64
	if err := db.Model(&Sale{}).Where("business_id = ?", businessID).Count(&saleCount).Error; err != nil {
		t.Fatalf("count sales: %v", err)
	}
	if saleCount != 0 {
		t.Fatalf("sales persisted = %d, want 0", saleCount)
	}
}
