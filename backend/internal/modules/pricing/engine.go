package pricing

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/businessos/backend/internal/shared/tax"
)

const percentBase = int64(10000)

// Evaluate prices a document from loaded configuration. It is pure: callers
// load rules, the promo code and the loyalty balance, then persist the result.
//
// Precedence is fixed and documented in docs/PRICING.md:
//  1. one best volume rule per line
//  2. promo code
//  3. loyalty redemption
//  4. manual discount
//
// Only the final total is reduced by discounts. Tax keeps the current
// pre-discount behaviour; see the documentation for that limitation.
func Evaluate(input QuoteInput, ctx Context) Quote {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	completed := CompletedSale(input.SaleType)

	quote := Quote{
		LoyaltyEnabled:         ctx.Loyalty.Enabled,
		LoyaltyAvailablePoints: ctx.PointsBalance,
		LoyaltyPointValueCents: ctx.Loyalty.PointValueCents,
		LoyaltyMinRedeemPoints: ctx.Loyalty.MinRedeemPoints,
		Lines:                  make([]LineQuote, 0, len(input.Lines)),
		Messages:               []string{},
	}

	for _, line := range input.Lines {
		lineQuote := LineQuote{
			ProductID: line.ProductID,
			Quantity:  line.Quantity,
			UnitPrice: line.UnitPrice,
			Subtotal:  line.Gross,
			Total:     line.Gross,
		}
		if rule, discount := bestRule(ctx.Rules, line); rule != nil {
			lineQuote.Discount = discount
			lineQuote.RuleID = &rule.ID
			lineQuote.RuleName = rule.Name
			lineQuote.Total = line.Gross - discount
		}
		quote.Subtotal += line.Gross
		quote.RuleDiscount += lineQuote.Discount
		quote.Lines = append(quote.Lines, lineQuote)
	}

	base := quote.Subtotal - quote.RuleDiscount
	if base < 0 {
		base = 0
	}

	quote.PromoCode = NormalizeCode(input.PromoCode)
	if quote.PromoCode != "" {
		applyPromo(&quote, input, ctx, completed, base, now)
	}

	remaining := base - quote.PromoDiscount
	if remaining < 0 {
		remaining = 0
	}

	if input.LoyaltyPoints > 0 {
		applyLoyalty(&quote, input, ctx, completed, base, remaining)
	}

	remaining = base - quote.PromoDiscount - quote.LoyaltyDiscount
	if remaining < 0 {
		remaining = 0
	}

	switch {
	case input.ManualDiscount < 0:
		quote.Messages = append(quote.Messages, "Manual discount cannot be negative.")
	case input.ManualDiscount > remaining:
		quote.Messages = append(quote.Messages, "Manual discount cannot exceed the remaining total.")
	default:
		quote.ManualDiscount = input.ManualDiscount
	}

	quote.Discount = quote.RuleDiscount + quote.PromoDiscount + quote.LoyaltyDiscount + quote.ManualDiscount
	quote.Total = quote.Subtotal - quote.Discount
	if quote.Total < 0 {
		quote.Total = 0
	}

	if completed && input.CustomerID != nil && ctx.Loyalty.Enabled && quote.Total > 0 {
		quote.LoyaltyPointsEarned = earnedPoints(quote.Total, ctx.Loyalty.EarnPointsPer100)
	}

	return quote
}

func applyPromo(quote *Quote, input QuoteInput, ctx Context, completed bool, base int64, now time.Time) {
	if !completed {
		quote.Messages = append(quote.Messages, "Promo codes apply to completed sales only.")
		return
	}
	promo := ctx.Promo
	if promo == nil {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s was not found.", quote.PromoCode))
		return
	}
	if !promo.Active {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s is no longer active.", promo.Code))
		return
	}
	if promo.StartsAt != nil && now.Before(*promo.StartsAt) {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s is not valid yet.", promo.Code))
		return
	}
	if promo.EndsAt != nil && !now.Before(*promo.EndsAt) {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s has expired.", promo.Code))
		return
	}
	if promo.MaxUses > 0 && promo.UsedCount >= promo.MaxUses {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s has reached its usage limit.", promo.Code))
		return
	}
	if base < promo.MinSubtotal {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s needs a subtotal of at least %d.", promo.Code, promo.MinSubtotal))
		return
	}

	discount, err := discountAmount(promo.DiscountType, promo.Value, base)
	if err != nil {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s is misconfigured.", promo.Code))
		return
	}
	if discount <= 0 {
		quote.Messages = append(quote.Messages, fmt.Sprintf("Promo code %s has no effect on this sale.", promo.Code))
		return
	}

	quote.PromoValid = true
	quote.PromoDiscount = discount
	quote.PromoID = &promo.ID
	quote.PromoCode = promo.Code
}

func applyLoyalty(quote *Quote, input QuoteInput, ctx Context, completed bool, base, remaining int64) {
	switch {
	case !completed:
		quote.Messages = append(quote.Messages, "Loyalty points can only be redeemed on completed sales.")
		return
	case input.CustomerID == nil:
		quote.Messages = append(quote.Messages, "Select a customer to redeem loyalty points.")
		return
	case !ctx.Loyalty.Enabled:
		quote.Messages = append(quote.Messages, "Loyalty points are not enabled for this business.")
		return
	case ctx.Loyalty.PointValueCents <= 0:
		quote.Messages = append(quote.Messages, "Loyalty point value is misconfigured.")
		return
	case input.LoyaltyPoints < ctx.Loyalty.MinRedeemPoints:
		quote.Messages = append(quote.Messages, fmt.Sprintf("Redeem at least %d loyalty points.", ctx.Loyalty.MinRedeemPoints))
		return
	case ctx.PointsBalance < input.LoyaltyPoints:
		quote.Messages = append(quote.Messages, "The customer does not have enough loyalty points.")
		return
	}

	maxByPercent, err := tax.Prorate(base, ctx.Loyalty.MaxRedeemPercent, 100)
	if err != nil {
		quote.Messages = append(quote.Messages, "Loyalty redemption limit is misconfigured.")
		return
	}
	capAmount := maxByPercent
	if remaining < capAmount {
		capAmount = remaining
	}
	if capAmount < 0 {
		capAmount = 0
	}

	maxPoints := capAmount / ctx.Loyalty.PointValueCents
	used := input.LoyaltyPoints
	if used > maxPoints {
		used = maxPoints
	}
	if used <= 0 {
		quote.Messages = append(quote.Messages, "Loyalty points cannot reduce this total further.")
		return
	}

	quote.LoyaltyPointsRedeemed = used
	quote.LoyaltyDiscount = used * ctx.Loyalty.PointValueCents
}

// bestRule returns the single best eligible rule for a line. Higher priority
// wins, then the more specific scope, then the larger discount, then the lower
// rule ID so the choice is stable across calls.
func bestRule(rules []Rule, line LineInput) (*Rule, int64) {
	var best *Rule
	var bestDiscount int64
	bestSpecificity := -1

	for i := range rules {
		rule := &rules[i]
		if !rule.Active || !ruleMatches(*rule, line) {
			continue
		}
		discount, err := discountAmount(rule.DiscountType, rule.Value, line.Gross)
		if err != nil || discount <= 0 {
			continue
		}
		specificity := scopeSpecificity(rule.Scope)
		switch {
		case best == nil,
			rule.Priority > best.Priority,
			rule.Priority == best.Priority && specificity > bestSpecificity,
			rule.Priority == best.Priority && specificity == bestSpecificity && discount > bestDiscount,
			rule.Priority == best.Priority && specificity == bestSpecificity && discount == bestDiscount && rule.ID.String() < best.ID.String():
			best = rule
			bestDiscount = discount
			bestSpecificity = specificity
		}
	}
	return best, bestDiscount
}

func ruleMatches(rule Rule, line LineInput) bool {
	if line.Quantity < rule.MinQuantity {
		return false
	}
	switch rule.Scope {
	case ScopeProduct:
		return rule.ProductID != nil && *rule.ProductID == line.ProductID
	case ScopeCategory:
		return strings.EqualFold(strings.TrimSpace(rule.Category), strings.TrimSpace(line.Category))
	case ScopeAll:
		return true
	default:
		return false
	}
}

func scopeSpecificity(scope Scope) int {
	switch scope {
	case ScopeProduct:
		return 3
	case ScopeCategory:
		return 2
	case ScopeAll:
		return 1
	default:
		return 0
	}
}

func discountAmount(discountType DiscountType, value, base int64) (int64, error) {
	if value <= 0 || base <= 0 {
		return 0, nil
	}
	switch discountType {
	case DiscountPercent:
		if value > percentBase {
			return 0, fmt.Errorf("percent value %d exceeds 100%%", value)
		}
		return tax.Prorate(base, value, percentBase)
	case DiscountFixed:
		if value > base {
			return base, nil
		}
		return value, nil
	default:
		return 0, fmt.Errorf("unknown discount type %q", discountType)
	}
}

// earnedPoints returns floor(total * pointsPer100 / 10000) without overflow.
func earnedPoints(total, pointsPer100 int64) int64 {
	if total <= 0 || pointsPer100 <= 0 {
		return 0
	}
	numerator := new(big.Int).Mul(big.NewInt(total), big.NewInt(pointsPer100))
	quotient := new(big.Int).Quo(numerator, big.NewInt(percentBase))
	if !quotient.IsInt64() {
		return 0
	}
	return quotient.Int64()
}
