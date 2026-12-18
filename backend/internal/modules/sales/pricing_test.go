package sales

import (
	"context"
	"errors"
	"testing"

	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const testPromoCode = "SAVE10"

type fakeQuoter struct {
	ctx        pricing.Context
	quoteErr   error
	commitErr  error
	lastInput  pricing.QuoteInput
	quoteCalls int
	commits    []*pricing.CommitInput
}

func (f *fakeQuoter) Quote(_ context.Context, input pricing.QuoteInput) (pricing.Quote, error) {
	f.quoteCalls++
	f.lastInput = input
	if f.quoteErr != nil {
		return pricing.Quote{}, f.quoteErr
	}
	return pricing.Evaluate(input, f.ctx), nil
}

func (f *fakeQuoter) CommitTx(_ *gorm.DB, input *pricing.CommitInput) error {
	if f.commitErr != nil {
		return f.commitErr
	}
	if input.ComputeEarn {
		input.LoyaltyPointsEarned = input.TotalAmount / 1000
	}
	copyInput := *input
	f.commits = append(f.commits, &copyInput)
	return nil
}

func pricingFixture() (uuid.UUID, uuid.UUID, *pricing.PromoCode, pricing.Context) {
	businessID := uuid.New()
	customerID := uuid.New()
	rule := pricing.Rule{
		ID:           uuid.New(),
		Name:         "Bulk 2+",
		Scope:        pricing.ScopeAll,
		MinQuantity:  2,
		DiscountType: pricing.DiscountPercent,
		Value:        1000,
		Active:       true,
	}
	promo := &pricing.PromoCode{
		ID:           uuid.New(),
		BusinessID:   businessID,
		Code:         testPromoCode,
		DiscountType: pricing.DiscountFixed,
		Value:        300,
		MaxUses:      5,
		Active:       true,
	}
	ctx := pricing.Context{
		Rules: []pricing.Rule{rule},
		Promo: promo,
		Loyalty: pricing.LoyaltySettings{
			BusinessID:       businessID,
			Enabled:          true,
			EarnPointsPer100: 100,
			PointValueCents:  100,
			MinRedeemPoints:  10,
			MaxRedeemPercent: 50,
		},
		PointsBalance: 20,
	}
	return businessID, customerID, promo, ctx
}

func TestPreviewMatchesCreateSalePricing(t *testing.T) {
	businessID, customerID, promo, ctx := pricingFixture()
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	quoter := &fakeQuoter{ctx: ctx}
	lookup := fakeProductLookup{prices: map[uuid.UUID]products.Pricing{
		productID: {Name: testProductName, Category: "Building", Price: 1000, CostPrice: 500},
	}}
	service := NewService(repo, nil, lookup, nil, nil, nil, quoter)
	input := CreateSaleInput{
		BusinessID:    businessID,
		CustomerID:    &customerID,
		SaleType:      SaleTypeCash,
		Discount:      100,
		PromoCode:     " save10 ",
		LoyaltyPoints: 15,
		Items:         []SaleItemInput{{ProductID: productID, Quantity: 2}},
	}

	quote, err := service.Preview(input)
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	if !quote.Valid() {
		t.Fatalf("preview messages = %v", quote.Messages)
	}
	if quote.Subtotal != 2000 || quote.RuleDiscount != 200 || quote.PromoDiscount != 300 ||
		quote.LoyaltyDiscount != 900 || quote.ManualDiscount != 100 ||
		quote.Discount != 1500 || quote.Total != 500 {
		t.Fatalf("quote breakdown = %+v", quote)
	}
	if quote.LoyaltyPointsRedeemed != 9 || quote.LoyaltyPointsEarned != 5 {
		t.Fatalf("points redeemed=%d earned=%d, want 9/5", quote.LoyaltyPointsRedeemed, quote.LoyaltyPointsEarned)
	}
	if quoter.lastInput.PromoCode != testPromoCode || quoter.lastInput.Now.IsZero() {
		t.Fatalf("quote input = %+v", quoter.lastInput)
	}

	sale, err := service.CreateSale(input)
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if sale.TotalAmount != quote.Total || sale.Discount != quote.Discount ||
		sale.RuleDiscount != quote.RuleDiscount || sale.PromoDiscount != quote.PromoDiscount ||
		sale.LoyaltyDiscount != quote.LoyaltyDiscount || sale.ManualDiscount != quote.ManualDiscount ||
		sale.TaxAmount != quote.TaxAmount || sale.PromoCode != testPromoCode {
		t.Fatalf("sale = %+v, quote = %+v", sale, quote)
	}
	if sale.LoyaltyPointsRedeemed != 9 || sale.LoyaltyPointsEarned != 5 {
		t.Fatalf("sale points = %d/%d", sale.LoyaltyPointsRedeemed, sale.LoyaltyPointsEarned)
	}
	if len(sale.LineItems) != 1 || sale.LineItems[0].DiscountAmount != 200 || sale.LineItems[0].DiscountRuleName != "Bulk 2+" {
		t.Fatalf("line snapshot = %+v", sale.LineItems)
	}
	if repo.hook == nil {
		t.Fatal("completed sale must receive a pricing commit hook")
	}
	if err := repo.hook(nil, sale); err != nil {
		t.Fatalf("hook failed: %v", err)
	}
	if len(quoter.commits) != 1 {
		t.Fatalf("commit calls = %d, want 1", len(quoter.commits))
	}
	commit := quoter.commits[0]
	if commit.PromoID == nil || *commit.PromoID != promo.ID || commit.PromoCode != testPromoCode ||
		commit.LoyaltyPointsRedeemed != 9 || commit.LoyaltyPointsEarned != 5 ||
		commit.CustomerID == nil || *commit.CustomerID != customerID || commit.TotalAmount != 500 {
		t.Fatalf("commit input = %+v", commit)
	}
}

func TestCreateSaleQuotationSkipsPricingCommit(t *testing.T) {
	businessID, customerID, _, ctx := pricingFixture()
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	quoter := &fakeQuoter{ctx: ctx}
	lookup := fakeProductLookup{prices: map[uuid.UUID]products.Pricing{
		productID: {Name: testProductName, Category: "Building", Price: 1000, CostPrice: 500},
	}}
	service := NewService(repo, nil, lookup, nil, nil, nil, quoter)

	sale, err := service.CreateSale(CreateSaleInput{
		BusinessID: businessID,
		CustomerID: &customerID,
		SaleType:   SaleTypeQuotation,
		Discount:   100,
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateSale quotation failed: %v", err)
	}
	if sale.RuleDiscount != 200 || sale.ManualDiscount != 100 || sale.TotalAmount != 1700 {
		t.Fatalf("quotation pricing = %+v", sale)
	}
	if repo.hook != nil {
		t.Fatal("quotation must not receive a commit hook")
	}
}

func TestCreateSaleRejectsPricingMessages(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	quoter := &fakeQuoter{ctx: pricing.Context{
		Loyalty: pricing.DefaultLoyaltySettings(businessID),
	}}
	lookup := fakeProductLookup{prices: map[uuid.UUID]products.Pricing{
		productID: {Name: testProductName, Price: 1000},
	}}
	service := NewService(repo, nil, lookup, nil, nil, nil, quoter)

	_, err := service.CreateSale(CreateSaleInput{
		BusinessID: businessID,
		SaleType:   SaleTypeCash,
		PromoCode:  "NOPE",
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 1}},
	})
	var pricingErr *PricingError
	if !errors.As(err, &pricingErr) || pricingErr.Error() == "" {
		t.Fatalf("err = %v, want PricingError", err)
	}
	if repo.created != nil {
		t.Fatal("rejected sale must not be persisted")
	}

	_, err = service.CreateSale(CreateSaleInput{
		BusinessID: businessID,
		SaleType:   SaleTypeCash,
		Discount:   5000,
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 1}},
	})
	if !errors.Is(err, ErrInvalidDiscount) {
		t.Fatalf("manual discount err = %v, want ErrInvalidDiscount", err)
	}
}

func TestCreateSalePropagatesQuoterErrors(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	quoter := &fakeQuoter{quoteErr: errors.New("pricing db down")}
	lookup := fakeProductLookup{prices: map[uuid.UUID]products.Pricing{
		productID: {Name: testProductName, Price: 1000},
	}}
	service := NewService(repo, nil, lookup, nil, nil, nil, quoter)
	if _, err := service.CreateSale(CreateSaleInput{
		BusinessID: businessID,
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 1}},
	}); err == nil || err.Error() != "pricing db down" {
		t.Fatalf("err = %v, want pricing db down", err)
	}
	if repo.created != nil {
		t.Fatal("sale must not persist when pricing fails")
	}
}

func TestConvertQuotationComputesLoyaltyEarnOnce(t *testing.T) {
	businessID := uuid.New()
	customerID := uuid.New()
	repo := &fakeSaleRepository{}
	quoter := &fakeQuoter{}
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil, quoter)

	sale, err := service.ConvertQuotation(uuid.New(), businessID, ConvertInput{SaleType: SaleTypeCash})
	if err != nil {
		t.Fatalf("ConvertQuotation failed: %v", err)
	}
	sale.BusinessID = businessID
	sale.CustomerID = &customerID
	sale.TotalAmount = 5000
	if repo.hook == nil {
		t.Fatal("conversion must receive a commit hook")
	}
	if err := repo.hook(nil, sale); err != nil {
		t.Fatalf("conversion hook failed: %v", err)
	}
	if len(quoter.commits) != 1 {
		t.Fatalf("commit calls = %d, want 1", len(quoter.commits))
	}
	commit := quoter.commits[0]
	if !commit.ComputeEarn || commit.PromoID != nil || commit.LoyaltyPointsRedeemed != 0 || commit.TotalAmount != 5000 {
		t.Fatalf("conversion commit = %+v", commit)
	}
	if sale.LoyaltyPointsEarned != 5 {
		t.Fatalf("converted earned = %d, want 5", sale.LoyaltyPointsEarned)
	}
}
