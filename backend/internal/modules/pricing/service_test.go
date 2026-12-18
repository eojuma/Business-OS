package pricing

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type fakeRepository struct {
	rules         []Rule
	promos        []PromoCode
	promo         *PromoCode
	settings      LoyaltySettings
	balance       int64
	productExists bool

	createRuleErr  error
	createPromoErr error
	createRuleArg  *Rule
	savedRule      *Rule
	createdPromo   *PromoCode
	savedPromo     *PromoCode
	savedSettings  *LoyaltySettings
	quoteCtxArgs   struct {
		businessID uuid.UUID
		code       string
		customerID *uuid.UUID
	}
	commitInput *CommitInput
	commitErr   error
}

func (r *fakeRepository) ListRules(context.Context, uuid.UUID) ([]Rule, error) {
	return r.rules, nil
}

func (r *fakeRepository) FindRule(_ context.Context, businessID, id uuid.UUID) (*Rule, error) {
	for i := range r.rules {
		if r.rules[i].ID == id && r.rules[i].BusinessID == businessID {
			rule := r.rules[i]
			return &rule, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *fakeRepository) CreateRule(_ context.Context, rule *Rule) error {
	r.createRuleArg = rule
	if r.createRuleErr != nil {
		return r.createRuleErr
	}
	rule.ID = uuid.New()
	r.rules = append(r.rules, *rule)
	return nil
}

func (r *fakeRepository) SaveRule(_ context.Context, rule *Rule) error {
	r.savedRule = rule
	return nil
}

func (r *fakeRepository) ListPromoCodes(context.Context, uuid.UUID) ([]PromoCode, error) {
	return r.promos, nil
}

func (r *fakeRepository) FindPromoCode(_ context.Context, businessID, id uuid.UUID) (*PromoCode, error) {
	for i := range r.promos {
		if r.promos[i].ID == id && r.promos[i].BusinessID == businessID {
			promo := r.promos[i]
			return &promo, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *fakeRepository) FindPromoByCode(_ context.Context, businessID uuid.UUID, code string) (*PromoCode, error) {
	if r.promo != nil && r.promo.BusinessID == businessID && strings.EqualFold(r.promo.Code, code) {
		promo := *r.promo
		return &promo, nil
	}
	for i := range r.promos {
		if r.promos[i].BusinessID == businessID && strings.EqualFold(r.promos[i].Code, code) {
			promo := r.promos[i]
			return &promo, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *fakeRepository) CreatePromoCode(_ context.Context, promo *PromoCode) error {
	r.createdPromo = promo
	if r.createPromoErr != nil {
		return r.createPromoErr
	}
	promo.ID = uuid.New()
	return nil
}

func (r *fakeRepository) SavePromoCode(_ context.Context, promo *PromoCode) error {
	r.savedPromo = promo
	return nil
}

func (r *fakeRepository) GetLoyaltySettings(_ context.Context, businessID uuid.UUID) (LoyaltySettings, error) {
	if r.settings.BusinessID == uuid.Nil {
		return DefaultLoyaltySettings(businessID), nil
	}
	return r.settings, nil
}

func (r *fakeRepository) SaveLoyaltySettings(_ context.Context, settings *LoyaltySettings) error {
	r.savedSettings = settings
	return nil
}

func (r *fakeRepository) LoadQuoteContext(_ context.Context, businessID uuid.UUID, promoCode string, customerID *uuid.UUID) (Context, error) {
	r.quoteCtxArgs.businessID = businessID
	r.quoteCtxArgs.code = promoCode
	r.quoteCtxArgs.customerID = customerID
	settings := r.settings
	if settings.BusinessID == uuid.Nil {
		settings = DefaultLoyaltySettings(businessID)
	}
	return Context{Rules: r.rules, Promo: r.promo, Loyalty: settings, PointsBalance: r.balance}, nil
}

func (r *fakeRepository) CommitTx(_ *gorm.DB, input *CommitInput) error {
	r.commitInput = input
	return r.commitErr
}

func (r *fakeRepository) ProductExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return r.productExists, nil
}

func TestCreateRuleValidationAndDefaults(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	repo := &fakeRepository{productExists: true}
	svc := NewService(repo)

	rule, err := svc.CreateRule(context.Background(), businessID, RuleInput{
		Name:         "  Cement 10+  ",
		Scope:        ScopeProduct,
		ProductID:    &productID,
		Category:     "ignored",
		MinQuantity:  10,
		DiscountType: DiscountPercent,
		Value:        1000,
		Priority:     2,
	})
	if err != nil {
		t.Fatalf("CreateRule failed: %v", err)
	}
	if rule.Name != "Cement 10+" || rule.Category != "" || rule.ProductID == nil || *rule.ProductID != productID {
		t.Fatalf("rule = %+v", rule)
	}
	if !rule.Active || rule.BusinessID != businessID || rule.ID == uuid.Nil {
		t.Fatalf("rule defaults = %+v", rule)
	}

	category, err := svc.CreateRule(context.Background(), businessID, RuleInput{
		Name: testBuildingCategory, Scope: ScopeCategory, Category: "  Building  ", ProductID: &productID,
		MinQuantity: 1, DiscountType: DiscountFixed, Value: 500,
	})
	if err != nil {
		t.Fatalf("category rule failed: %v", err)
	}
	if category.Category != testBuildingCategory || category.ProductID != nil {
		t.Fatalf("category rule = %+v", category)
	}
}

func TestCreateRuleRejectsInvalidRules(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	cases := []struct {
		name   string
		input  RuleInput
		exists bool
	}{
		{"empty name", RuleInput{Name: "", Scope: ScopeAll, MinQuantity: 1, DiscountType: DiscountPercent, Value: 100}, true},
		{"invalid scope", RuleInput{Name: "x", Scope: "cart", MinQuantity: 1, DiscountType: DiscountPercent, Value: 100}, true},
		{"invalid type", RuleInput{Name: "x", Scope: ScopeAll, MinQuantity: 1, DiscountType: "bogus", Value: 100}, true},
		{"min quantity zero", RuleInput{Name: "x", Scope: ScopeAll, MinQuantity: 0, DiscountType: DiscountPercent, Value: 100}, true},
		{"zero value", RuleInput{Name: "x", Scope: ScopeAll, MinQuantity: 1, DiscountType: DiscountPercent, Value: 0}, true},
		{"percent over 10000", RuleInput{Name: "x", Scope: ScopeAll, MinQuantity: 1, DiscountType: DiscountPercent, Value: 10001}, true},
		{"product missing id", RuleInput{Name: "x", Scope: ScopeProduct, MinQuantity: 1, DiscountType: DiscountPercent, Value: 100}, true},
		{"product not in business", RuleInput{Name: "x", Scope: ScopeProduct, ProductID: &productID, MinQuantity: 1, DiscountType: DiscountPercent, Value: 100}, false},
		{"category empty", RuleInput{Name: "x", Scope: ScopeCategory, Category: "  ", MinQuantity: 1, DiscountType: DiscountPercent, Value: 100}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepository{productExists: tc.exists}
			_, err := NewService(repo).CreateRule(context.Background(), businessID, tc.input)
			if !errors.Is(err, ErrInvalidRule) {
				t.Fatalf("err = %v, want ErrInvalidRule", err)
			}
		})
	}
}

func TestUpdateRuleClearsIncompatibleScopeFields(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	ruleID := uuid.New()
	repo := &fakeRepository{
		productExists: true,
		rules: []Rule{{
			ID: ruleID, BusinessID: businessID, Name: "Old", Scope: ScopeProduct,
			ProductID: &productID, MinQuantity: 1, DiscountType: DiscountPercent, Value: 500, Active: true,
		}},
	}
	svc := NewService(repo)
	scope := ScopeCategory
	category := " Roofing "
	updated, err := svc.UpdateRule(context.Background(), businessID, ruleID, RuleUpdate{Scope: &scope, Category: &category})
	if err != nil {
		t.Fatalf("UpdateRule failed: %v", err)
	}
	if updated.Scope != ScopeCategory || updated.Category != "Roofing" || updated.ProductID != nil {
		t.Fatalf("updated = %+v", updated)
	}
	if repo.savedRule == nil || repo.savedRule.ID != ruleID {
		t.Fatal("expected rule to be saved")
	}

	if _, err := svc.UpdateRule(context.Background(), businessID, uuid.New(), RuleUpdate{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing rule err = %v, want ErrNotFound", err)
	}
	deactivated, err := svc.DeactivateRule(context.Background(), businessID, ruleID)
	if err != nil || deactivated.Active {
		t.Fatalf("deactivate = %+v err=%v", deactivated, err)
	}
}

func TestPromoCodeLifecycleAndValidation(t *testing.T) {
	businessID := uuid.New()
	otherID := uuid.New()
	repo := &fakeRepository{promos: []PromoCode{{
		ID: otherID, BusinessID: businessID, Code: testPromoCode, DiscountType: DiscountPercent, Value: 1000, Active: true,
	}}}
	svc := NewService(repo)

	if _, err := svc.CreatePromoCode(context.Background(), businessID, PromoInput{Code: " save10 ", DiscountType: DiscountFixed, Value: 100}); !errors.Is(err, ErrPromoCodeExists) {
		t.Fatalf("duplicate case err = %v, want ErrPromoCodeExists", err)
	}

	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	end := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	created, err := svc.CreatePromoCode(context.Background(), businessID, PromoInput{
		Code: " new15 ", Description: "  Launch ", DiscountType: DiscountPercent, Value: 1500,
		MinSubtotal: 1000, StartsAt: &start, EndsAt: &end, MaxUses: 5,
	})
	if err != nil {
		t.Fatalf("CreatePromoCode failed: %v", err)
	}
	if created.Code != "NEW15" || created.Description != "Launch" || !created.Active || created.ID == uuid.Nil {
		t.Fatalf("created = %+v", created)
	}

	repo.rules = nil
	repo.promos = append(repo.promos, *created)
	repo.createPromoErr = gorm.ErrDuplicatedKey
	if _, err := svc.CreatePromoCode(context.Background(), businessID, PromoInput{Code: "RACE", DiscountType: DiscountFixed, Value: 100}); !errors.Is(err, ErrPromoCodeExists) {
		t.Fatalf("repo duplicate err = %v, want ErrPromoCodeExists", err)
	}

	newCode := "new15"
	cleared := OptionalTime{Set: true, Value: nil}
	updated, err := svc.UpdatePromoCode(context.Background(), businessID, created.ID, PromoUpdate{Code: &newCode, EndsAt: cleared})
	if err != nil {
		t.Fatalf("UpdatePromoCode failed: %v", err)
	}
	if updated.Code != "NEW15" || updated.EndsAt != nil {
		t.Fatalf("updated = %+v", updated)
	}

	// Reusing another promo's code is rejected.
	duplicate := testPromoCode
	if _, err := svc.UpdatePromoCode(context.Background(), businessID, created.ID, PromoUpdate{Code: &duplicate}); !errors.Is(err, ErrPromoCodeExists) {
		t.Fatalf("code collision err = %v, want ErrPromoCodeExists", err)
	}

	deactivated, err := svc.DeactivatePromoCode(context.Background(), businessID, created.ID)
	if err != nil || deactivated.Active {
		t.Fatalf("deactivate = %+v err=%v", deactivated, err)
	}

	if _, err := svc.UpdatePromoCode(context.Background(), businessID, uuid.New(), PromoUpdate{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing promo err = %v, want ErrNotFound", err)
	}
}

func TestPromoValidationRejectsBadConfig(t *testing.T) {
	businessID := uuid.New()
	same := time.Now().UTC()
	cases := []struct {
		name  string
		input PromoInput
	}{
		{"short code", PromoInput{Code: "AB", DiscountType: DiscountFixed, Value: 100}},
		{"bad chars", PromoInput{Code: "BAD CODE", DiscountType: DiscountFixed, Value: 100}},
		{"long code", PromoInput{Code: strings.Repeat("A", 33), DiscountType: DiscountFixed, Value: 100}},
		{"bad type", PromoInput{Code: testPromoCode, DiscountType: "other", Value: 100}},
		{"zero value", PromoInput{Code: testPromoCode, DiscountType: DiscountFixed, Value: 0}},
		{"percent too high", PromoInput{Code: testPromoCode, DiscountType: DiscountPercent, Value: 10001}},
		{"negative min subtotal", PromoInput{Code: testPromoCode, DiscountType: DiscountFixed, Value: 100, MinSubtotal: -1}},
		{"negative max uses", PromoInput{Code: testPromoCode, DiscountType: DiscountFixed, Value: 100, MaxUses: -1}},
		{"window equal", PromoInput{Code: testPromoCode, DiscountType: DiscountFixed, Value: 100, StartsAt: &same, EndsAt: &same}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepository{}
			_, err := NewService(repo).CreatePromoCode(context.Background(), businessID, tc.input)
			if !errors.Is(err, ErrInvalidPromoCode) {
				t.Fatalf("err = %v, want ErrInvalidPromoCode", err)
			}
		})
	}
}

func TestLoyaltySettingsDefaultsAndValidation(t *testing.T) {
	businessID := uuid.New()
	repo := &fakeRepository{}
	svc := NewService(repo)

	defaults, err := svc.GetLoyaltySettings(context.Background(), businessID)
	if err != nil {
		t.Fatalf("GetLoyaltySettings failed: %v", err)
	}
	if defaults.Enabled || defaults.EarnPointsPer100 != 1 || defaults.PointValueCents != 100 || defaults.MinRedeemPoints != 100 || defaults.MaxRedeemPercent != 50 {
		t.Fatalf("defaults = %+v", defaults)
	}

	enabled := true
	earn := int64(3)
	value := int64(50)
	minRedeem := int64(25)
	maxPercent := int64(75)
	saved, err := svc.UpdateLoyaltySettings(context.Background(), businessID, LoyaltySettingsUpdate{
		Enabled: &enabled, EarnPointsPer100: &earn, PointValueCents: &value,
		MinRedeemPoints: &minRedeem, MaxRedeemPercent: &maxPercent,
	})
	if err != nil {
		t.Fatalf("UpdateLoyaltySettings failed: %v", err)
	}
	if !saved.Enabled || saved.BusinessID != businessID || saved.EarnPointsPer100 != 3 || saved.PointValueCents != 50 || saved.MaxRedeemPercent != 75 {
		t.Fatalf("saved = %+v", saved)
	}
	if repo.savedSettings == nil {
		t.Fatal("expected settings to be persisted")
	}

	negative, zero, negativeMin, tooHigh := int64(-1), int64(0), int64(-1), int64(101)
	badCases := []LoyaltySettingsUpdate{
		{EarnPointsPer100: &negative},
		{PointValueCents: &zero},
		{MinRedeemPoints: &negativeMin},
		{MaxRedeemPercent: &tooHigh},
	}
	for _, update := range badCases {
		repo.settings = LoyaltySettings{}
		if _, err := svc.UpdateLoyaltySettings(context.Background(), businessID, update); !errors.Is(err, ErrInvalidLoyaltySettings) {
			t.Fatalf("update %+v err = %v, want ErrInvalidLoyaltySettings", update, err)
		}
	}
}

func TestQuoteNormalizesPromoAndUsesRepositoryContext(t *testing.T) {
	businessID := uuid.New()
	customerID := uuid.New()
	productID := uuid.New()
	repo := &fakeRepository{
		balance: 40,
		promo: &PromoCode{
			ID: uuid.New(), BusinessID: businessID, Code: testPromoCode,
			DiscountType: DiscountPercent, Value: 1000, Active: true,
		},
		settings: LoyaltySettings{
			BusinessID: businessID, Enabled: true, EarnPointsPer100: 2,
			PointValueCents: 100, MinRedeemPoints: 10, MaxRedeemPercent: 50,
		},
	}
	svc := NewService(repo)

	quote, err := svc.Quote(context.Background(), QuoteInput{
		BusinessID:     businessID,
		CustomerID:     &customerID,
		SaleType:       "cash",
		PromoCode:      " save10 ",
		LoyaltyPoints:  20,
		ManualDiscount: 100,
		Lines:          []LineInput{{ProductID: productID, Quantity: 1, UnitPrice: 1000, Gross: 1000}},
		Now:            testNow,
	})
	if err != nil {
		t.Fatalf("Quote failed: %v", err)
	}
	if repo.quoteCtxArgs.code != testPromoCode || repo.quoteCtxArgs.businessID != businessID {
		t.Fatalf("repo args = %+v", repo.quoteCtxArgs)
	}
	// Promo takes 10% (100). Loyalty is capped at 50% of the post-rule base
	// (500 cents = 5 points), leaving 400 for the 100 manual discount.
	if len(quote.Messages) != 0 {
		t.Fatalf("messages = %v", quote.Messages)
	}
	if quote.PromoDiscount != 100 || quote.LoyaltyPointsRedeemed != 5 || quote.LoyaltyDiscount != 500 || quote.ManualDiscount != 100 || quote.Total != 300 {
		t.Fatalf("quote = %+v", quote)
	}
	if quote.LoyaltyPointsEarned != 0 || quote.Subtotal != 1000 {
		t.Fatalf("earned=%d subtotal=%d", quote.LoyaltyPointsEarned, quote.Subtotal)
	}

	commitErr := errors.New("boom")
	repo.commitErr = commitErr
	input := &CommitInput{BusinessID: businessID, SaleID: uuid.New()}
	if err := svc.CommitTx(nil, input); !errors.Is(err, commitErr) {
		t.Fatalf("CommitTx err = %v, want boom", err)
	}
	if repo.commitInput != input {
		t.Fatal("expected CommitTx to forward input pointer")
	}
}
