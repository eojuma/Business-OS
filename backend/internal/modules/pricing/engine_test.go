package pricing

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	testBuildingCategory = "Building"
	testPromoCode        = "SAVE10"
)

var testNow = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

func testLine(price int64, qty int64, category string) LineInput {
	id := uuid.New()
	return LineInput{ProductID: id, Category: category, Quantity: qty, UnitPrice: price, Gross: price * qty}
}

func testRule(scope Scope, name string, priority int, typ DiscountType, value int64, minQty int64) Rule {
	return Rule{
		ID:           uuid.New(),
		Name:         name,
		Scope:        scope,
		MinQuantity:  minQty,
		DiscountType: typ,
		Value:        value,
		Priority:     priority,
		Active:       true,
	}
}

func baseContext() Context {
	return Context{Loyalty: DefaultLoyaltySettings(uuid.New())}
}

func TestEvaluateRulePrecedenceAndTieBreakers(t *testing.T) {
	line := testLine(1000, 2, testBuildingCategory)
	productID := line.ProductID

	productLow := testRule(ScopeProduct, "product-low", 1, DiscountPercent, 2000, 1)
	productLow.ProductID = &productID
	categoryHigh := testRule(ScopeCategory, "category-high", 5, DiscountPercent, 500, 1)
	categoryHigh.Category = "building"
	allSamePriority := testRule(ScopeAll, "all", 5, DiscountPercent, 900, 1)

	t.Run("priority beats specificity", func(t *testing.T) {
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{productLow, categoryHigh}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if len(q.Messages) != 0 || q.Lines[0].RuleName != "category-high" {
			t.Fatalf("rule = %q messages=%v, want category-high", q.Lines[0].RuleName, q.Messages)
		}
	})

	t.Run("specificity breaks equal priority", func(t *testing.T) {
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{allSamePriority, categoryHigh, productLow}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "category-high" {
			t.Fatalf("rule = %q, want category-high (priority 5 category beats priority 5 all)", q.Lines[0].RuleName)
		}
		productSame := testRule(ScopeProduct, "product-same", 5, DiscountPercent, 100, 1)
		productSame.ProductID = &productID
		q = Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{allSamePriority, categoryHigh, productSame}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "product-same" {
			t.Fatalf("rule = %q, want product-same", q.Lines[0].RuleName)
		}
	})

	t.Run("largest discount breaks equal priority and specificity", func(t *testing.T) {
		small := testRule(ScopeAll, "small", 0, DiscountPercent, 500, 1)
		large := testRule(ScopeAll, "large", 0, DiscountPercent, 1500, 1)
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{small, large}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "large" {
			t.Fatalf("rule = %q, want large", q.Lines[0].RuleName)
		}
	})

	t.Run("lowest rule id breaks exact ties", func(t *testing.T) {
		first := testRule(ScopeAll, "tie-a", 0, DiscountPercent, 1000, 1)
		second := testRule(ScopeAll, "tie-b", 0, DiscountPercent, 1000, 1)
		first.ID = uuid.MustParse("00000000-0000-0000-0000-000000000001")
		second.ID = uuid.MustParse("00000000-0000-0000-0000-000000000002")
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{second, first}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "tie-a" {
			t.Fatalf("rule = %q, want tie-a", q.Lines[0].RuleName)
		}
		// Input order must not change the outcome.
		q = Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{first, second}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "tie-a" {
			t.Fatalf("reversed input rule = %q, want tie-a", q.Lines[0].RuleName)
		}
	})
}

func TestEvaluateRuleEligibilityAndAmounts(t *testing.T) {
	line := testLine(1000, 4, "  Building ")
	productID := line.ProductID

	t.Run("tiers pick highest eligible rule", func(t *testing.T) {
		qty2 := testRule(ScopeAll, "qty2", 0, DiscountPercent, 500, 2)
		qty4 := testRule(ScopeAll, "qty4", 0, DiscountPercent, 1000, 4)
		qty10 := testRule(ScopeAll, "qty10", 0, DiscountPercent, 2000, 10)
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{qty2, qty4, qty10}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "qty4" || q.Lines[0].Discount != 400 {
			t.Fatalf("rule = %q discount=%d, want qty4/400", q.Lines[0].RuleName, q.Lines[0].Discount)
		}
		small := LineInput{ProductID: line.ProductID, Category: testBuildingCategory, Quantity: 1, UnitPrice: 1000, Gross: 1000}
		q = Evaluate(QuoteInput{Lines: []LineInput{small}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{qty2, qty4, qty10}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].Discount != 0 || q.Lines[0].RuleID != nil {
			t.Fatalf("below min quantity got discount=%d rule=%v", q.Lines[0].Discount, q.Lines[0].RuleID)
		}
	})

	t.Run("inactive rule ignored", func(t *testing.T) {
		rule := testRule(ScopeAll, "inactive", 10, DiscountPercent, 5000, 1)
		rule.Active = false
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{rule}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].Discount != 0 {
			t.Fatalf("discount = %d, want 0", q.Lines[0].Discount)
		}
	})

	t.Run("category match is case insensitive and trimmed", func(t *testing.T) {
		rule := testRule(ScopeCategory, "building", 0, DiscountPercent, 1000, 1)
		rule.Category = "building"
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{rule}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].RuleName != "building" {
			t.Fatalf("rule = %q, want building", q.Lines[0].RuleName)
		}
	})

	t.Run("product rule only matches that product", func(t *testing.T) {
		rule := testRule(ScopeProduct, "specific", 0, DiscountPercent, 1000, 1)
		other := uuid.New()
		rule.ProductID = &other
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{rule}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].Discount != 0 {
			t.Fatalf("discount = %d, want 0", q.Lines[0].Discount)
		}
		rule.ProductID = &productID
		q = Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{rule}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].Discount != 400 {
			t.Fatalf("discount = %d, want 400", q.Lines[0].Discount)
		}
	})

	t.Run("fixed discount is capped at line gross", func(t *testing.T) {
		rule := testRule(ScopeAll, "big-fixed", 0, DiscountFixed, 99999, 1)
		q := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{rule}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].Discount != 4000 || q.Lines[0].Total != 0 {
			t.Fatalf("discount=%d total=%d, want 4000/0", q.Lines[0].Discount, q.Lines[0].Total)
		}
	})

	t.Run("percent rounds half up", func(t *testing.T) {
		small := LineInput{ProductID: uuid.New(), Quantity: 1, UnitPrice: 250, Gross: 250}
		rule := testRule(ScopeAll, "one-percent", 0, DiscountPercent, 100, 1)
		q := Evaluate(QuoteInput{Lines: []LineInput{small}, SaleType: "cash", Now: testNow}, Context{Rules: []Rule{rule}, Loyalty: DefaultLoyaltySettings(uuid.New())})
		if q.Lines[0].Discount != 3 {
			t.Fatalf("discount = %d, want 3 (2.5 rounded half up)", q.Lines[0].Discount)
		}
	})
}

func TestEvaluatePromoValidationAndAmounts(t *testing.T) {
	line := testLine(1000, 2, testBuildingCategory)
	start := testNow.Add(-time.Hour)
	end := testNow.Add(time.Hour)
	activePromo := func() *PromoCode {
		return &PromoCode{
			ID:           uuid.New(),
			Code:         testPromoCode,
			DiscountType: DiscountPercent,
			Value:        1000,
			StartsAt:     &start,
			EndsAt:       &end,
			MaxUses:      10,
			UsedCount:    0,
			Active:       true,
		}
	}

	run := func(promo *PromoCode, saleType string, code string, minSubtotal int64, rules []Rule) Quote {
		if promo != nil && minSubtotal > 0 {
			promo.MinSubtotal = minSubtotal
		}
		ctx := Context{Rules: rules, Promo: promo, Loyalty: DefaultLoyaltySettings(uuid.New())}
		return Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: saleType, PromoCode: code, Now: testNow}, ctx)
	}

	t.Run("valid promo applies after line rule", func(t *testing.T) {
		rule := testRule(ScopeAll, "rule", 0, DiscountPercent, 1000, 1)
		q := run(activePromo(), "cash", "  save10 ", 0, []Rule{rule})
		if len(q.Messages) != 0 || !q.PromoValid || q.PromoDiscount != 180 {
			t.Fatalf("promo=%d valid=%v messages=%v, want 180/true", q.PromoDiscount, q.PromoValid, q.Messages)
		}
		if q.RuleDiscount != 200 || q.Discount != 380 || q.Total != 1620 {
			t.Fatalf("totals rule=%d discount=%d total=%d", q.RuleDiscount, q.Discount, q.Total)
		}
		if q.PromoCode != testPromoCode {
			t.Fatalf("code = %q, want SAVE10", q.PromoCode)
		}
	})

	t.Run("window boundaries", func(t *testing.T) {
		promo := activePromo()
		promo.StartsAt = &testNow
		q := run(promo, "cash", testPromoCode, 0, nil)
		if !q.PromoValid {
			t.Fatalf("at starts_at promo should be valid: %v", q.Messages)
		}
		promo = activePromo()
		promo.EndsAt = &testNow
		q = run(promo, "cash", testPromoCode, 0, nil)
		if q.PromoValid || !containsMessage(q.Messages, "expired") {
			t.Fatalf("at ends_at promo should be expired: valid=%v messages=%v", q.PromoValid, q.Messages)
		}
	})

	t.Run("inactive not started expired and exhausted", func(t *testing.T) {
		promo := activePromo()
		promo.Active = false
		if q := run(promo, "cash", testPromoCode, 0, nil); q.PromoValid || !containsMessage(q.Messages, "no longer active") {
			t.Fatalf("inactive messages=%v", q.Messages)
		}
		promo = activePromo()
		future := testNow.Add(time.Hour)
		promo.StartsAt = &future
		if q := run(promo, "cash", testPromoCode, 0, nil); q.PromoValid || !containsMessage(q.Messages, "not valid yet") {
			t.Fatalf("future messages=%v", q.Messages)
		}
		promo = activePromo()
		promo.UsedCount = 10
		if q := run(promo, "cash", testPromoCode, 0, nil); q.PromoValid || !containsMessage(q.Messages, "usage limit") {
			t.Fatalf("exhausted messages=%v", q.Messages)
		}
	})

	t.Run("unlimited uses and min subtotal after rule", func(t *testing.T) {
		promo := activePromo()
		promo.MaxUses = 0
		promo.UsedCount = 999
		if q := run(promo, "cash", testPromoCode, 0, nil); !q.PromoValid {
			t.Fatalf("unlimited promo rejected: %v", q.Messages)
		}
		rule := testRule(ScopeAll, "rule", 0, DiscountPercent, 1000, 1)
		q := run(activePromo(), "cash", testPromoCode, 1900, []Rule{rule})
		if q.PromoValid || !containsMessage(q.Messages, "subtotal") {
			t.Fatalf("min_subtotal should use 1800 post-rule base: valid=%v messages=%v", q.PromoValid, q.Messages)
		}
	})

	t.Run("fixed promo capped at base", func(t *testing.T) {
		promo := activePromo()
		promo.DiscountType = DiscountFixed
		promo.Value = 99999
		q := run(promo, "cash", testPromoCode, 0, nil)
		if q.PromoDiscount != 2000 || q.Total != 0 {
			t.Fatalf("promo=%d total=%d, want 2000/0", q.PromoDiscount, q.Total)
		}
	})

	t.Run("not found and quotation rejected", func(t *testing.T) {
		q := run(nil, "cash", "NOPE", 0, nil)
		if q.PromoValid || !containsMessage(q.Messages, "not found") {
			t.Fatalf("missing promo messages=%v", q.Messages)
		}
		q = run(activePromo(), "quotation", testPromoCode, 0, nil)
		if q.PromoValid || !containsMessage(q.Messages, "completed sales only") {
			t.Fatalf("quotation promo messages=%v", q.Messages)
		}
	})
}

func TestEvaluateLoyaltyRedemptionAndEarning(t *testing.T) {
	customerID := uuid.New()
	productLine := testLine(10000, 1, testBuildingCategory)
	settings := LoyaltySettings{
		BusinessID:       uuid.New(),
		Enabled:          true,
		EarnPointsPer100: 2,
		PointValueCents:  100,
		MinRedeemPoints:  10,
		MaxRedeemPercent: 50,
	}

	run := func(points, balance int64, promo *PromoCode, saleType string, withCustomer bool) Quote {
		in := QuoteInput{Lines: []LineInput{productLine}, SaleType: saleType, LoyaltyPoints: points, Now: testNow}
		if withCustomer {
			in.CustomerID = &customerID
		}
		if promo != nil {
			in.PromoCode = promo.Code
		}
		return Evaluate(in, Context{Promo: promo, Loyalty: settings, PointsBalance: balance})
	}

	t.Run("redeems and earns on final total", func(t *testing.T) {
		q := run(20, 100, nil, "cash", true)
		if len(q.Messages) != 0 {
			t.Fatalf("messages = %v", q.Messages)
		}
		if q.LoyaltyPointsRedeemed != 20 || q.LoyaltyDiscount != 2000 || q.Total != 8000 {
			t.Fatalf("redeemed=%d discount=%d total=%d", q.LoyaltyPointsRedeemed, q.LoyaltyDiscount, q.Total)
		}
		if q.LoyaltyPointsEarned != 1 {
			t.Fatalf("earned = %d, want floor(8000*2/10000)=1", q.LoyaltyPointsEarned)
		}
	})

	t.Run("validation rejects missing prerequisites", func(t *testing.T) {
		if q := run(20, 100, nil, "quotation", true); !containsMessage(q.Messages, "completed sales") || q.LoyaltyDiscount != 0 {
			t.Fatalf("quotation messages=%v", q.Messages)
		}
		if q := run(20, 100, nil, "cash", false); !containsMessage(q.Messages, "Select a customer") || q.LoyaltyDiscount != 0 {
			t.Fatalf("no customer messages=%v", q.Messages)
		}
		if q := run(20, 5, nil, "cash", true); !containsMessage(q.Messages, "enough loyalty points") || q.LoyaltyDiscount != 0 {
			t.Fatalf("balance messages=%v", q.Messages)
		}
		if q := run(9, 100, nil, "cash", true); !containsMessage(q.Messages, "Redeem at least 10") || q.LoyaltyDiscount != 0 {
			t.Fatalf("min points messages=%v", q.Messages)
		}
		disabled := settings
		disabled.Enabled = false
		q := Evaluate(QuoteInput{Lines: []LineInput{productLine}, SaleType: "cash", LoyaltyPoints: 20, CustomerID: &customerID, Now: testNow}, Context{Loyalty: disabled, PointsBalance: 100})
		if !containsMessage(q.Messages, "not enabled") || q.LoyaltyDiscount != 0 {
			t.Fatalf("disabled messages=%v", q.Messages)
		}
	})

	t.Run("requested points are capped by percent and remaining", func(t *testing.T) {
		// 50% of 10000 = 5000 cents = max 50 points. Requesting 80 uses 50.
		q := run(80, 1000, nil, "cash", true)
		if q.LoyaltyPointsRedeemed != 50 || q.LoyaltyDiscount != 5000 {
			t.Fatalf("redeemed=%d discount=%d, want 50/5000", q.LoyaltyPointsRedeemed, q.LoyaltyDiscount)
		}
		// Promo leaves 3000 remaining; percent cap is 5000, remaining wins.
		promo := &PromoCode{ID: uuid.New(), Code: "FIXED", DiscountType: DiscountFixed, Value: 7000, Active: true}
		q = run(80, 1000, promo, "cash", true)
		if q.PromoDiscount != 7000 || q.LoyaltyPointsRedeemed != 30 || q.LoyaltyDiscount != 3000 || q.Total != 0 {
			t.Fatalf("remaining cap promo=%d redeemed=%d loyalty=%d total=%d", q.PromoDiscount, q.LoyaltyPointsRedeemed, q.LoyaltyDiscount, q.Total)
		}
	})

	t.Run("no earning for quotation or disabled loyalty", func(t *testing.T) {
		q := run(0, 0, nil, "quotation", true)
		if q.LoyaltyPointsEarned != 0 {
			t.Fatalf("quotation earned = %d, want 0", q.LoyaltyPointsEarned)
		}
		disabled := settings
		disabled.Enabled = false
		q = Evaluate(QuoteInput{Lines: []LineInput{productLine}, SaleType: "cash", CustomerID: &customerID, Now: testNow}, Context{Loyalty: disabled})
		if q.LoyaltyPointsEarned != 0 {
			t.Fatalf("disabled earned = %d, want 0", q.LoyaltyPointsEarned)
		}
		q = Evaluate(QuoteInput{Lines: []LineInput{productLine}, SaleType: "cash", Now: testNow}, Context{Loyalty: settings})
		if q.LoyaltyPointsEarned != 0 {
			t.Fatalf("walk-in earned = %d, want 0", q.LoyaltyPointsEarned)
		}
	})
}

func TestEvaluateManualDiscountAndCombinedPrecedence(t *testing.T) {
	line := testLine(10000, 1, testBuildingCategory)
	customerID := uuid.New()
	settings := LoyaltySettings{Enabled: true, EarnPointsPer100: 3, PointValueCents: 100, MinRedeemPoints: 10, MaxRedeemPercent: 50}
	promo := &PromoCode{ID: uuid.New(), Code: "FIVE", DiscountType: DiscountFixed, Value: 500, Active: true}

	q := Evaluate(QuoteInput{
		Lines:          []LineInput{line},
		SaleType:       "cash",
		CustomerID:     &customerID,
		PromoCode:      "five",
		LoyaltyPoints:  10,
		ManualDiscount: 2500,
		Now:            testNow,
	}, Context{
		Rules:         []Rule{testRule(ScopeAll, "ten", 0, DiscountPercent, 1000, 1)},
		Promo:         promo,
		Loyalty:       settings,
		PointsBalance: 50,
	})
	if len(q.Messages) != 0 {
		t.Fatalf("messages = %v", q.Messages)
	}
	// 10000 - 1000 rule = 9000; -500 promo = 8500; -1000 loyalty = 7500;
	// -2500 manual = 5000.
	if q.RuleDiscount != 1000 || q.PromoDiscount != 500 || q.LoyaltyDiscount != 1000 || q.ManualDiscount != 2500 {
		t.Fatalf("breakdown = %d/%d/%d/%d", q.RuleDiscount, q.PromoDiscount, q.LoyaltyDiscount, q.ManualDiscount)
	}
	if q.Discount != 5000 || q.Total != 5000 || q.LoyaltyPointsEarned != 1 {
		t.Fatalf("discount=%d total=%d earned=%d, want 5000/5000/1", q.Discount, q.Total, q.LoyaltyPointsEarned)
	}

	negative := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", ManualDiscount: -1, Now: testNow}, baseContext())
	if negative.ManualDiscount != 0 || !containsMessage(negative.Messages, "cannot be negative") {
		t.Fatalf("negative manual messages=%v", negative.Messages)
	}
	tooMuch := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", ManualDiscount: 10001, Now: testNow}, baseContext())
	if tooMuch.ManualDiscount != 0 || !containsMessage(tooMuch.Messages, "cannot exceed") {
		t.Fatalf("large manual messages=%v", tooMuch.Messages)
	}
	exact := Evaluate(QuoteInput{Lines: []LineInput{line}, SaleType: "cash", ManualDiscount: 10000, Now: testNow}, baseContext())
	if !exact.Valid() || exact.Total != 0 {
		t.Fatalf("exact manual total=%d messages=%v", exact.Total, exact.Messages)
	}
}

func TestEarnedPointsHandlesLargeValues(t *testing.T) {
	cases := []struct {
		total, rate, want int64
	}{
		{0, 2, 0},
		{9999, 1, 0},
		{10000, 1, 1},
		{19999, 2, 3},
		{-100, 2, 0},
		{10000, 0, 0},
		{1 << 62, 1, 461168601842738},
	}
	for _, tc := range cases {
		if got := earnedPoints(tc.total, tc.rate); got != tc.want {
			t.Fatalf("earnedPoints(%d, %d) = %d, want %d", tc.total, tc.rate, got, tc.want)
		}
	}
}

func containsMessage(messages []string, substr string) bool {
	for _, message := range messages {
		if strings.Contains(message, substr) {
			return true
		}
	}
	return false
}
