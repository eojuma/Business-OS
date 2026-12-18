package pricing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type fakeHandlerService struct {
	Service

	ruleInput    RuleInput
	promoInput   PromoInput
	loyaltyInput LoyaltySettingsUpdate
	productID    *uuid.UUID

	createRuleErr      error
	updateRuleErr      error
	deactivateRuleErr  error
	createPromoErr     error
	updatePromoErr     error
	deactivatePromoErr error
	updateLoyaltyErr   error
	listRulesErr       error

	rule     *Rule
	promo    *PromoCode
	settings LoyaltySettings
	rules    []Rule
	promos   []PromoCode
}

func (f *fakeHandlerService) ListRules(context.Context, uuid.UUID) ([]Rule, error) {
	return f.rules, f.listRulesErr
}

func (f *fakeHandlerService) CreateRule(_ context.Context, _ uuid.UUID, input RuleInput) (*Rule, error) {
	f.ruleInput = input
	f.productID = input.ProductID
	return f.rule, f.createRuleErr
}

func (f *fakeHandlerService) UpdateRule(context.Context, uuid.UUID, uuid.UUID, RuleUpdate) (*Rule, error) {
	return f.rule, f.updateRuleErr
}

func (f *fakeHandlerService) DeactivateRule(context.Context, uuid.UUID, uuid.UUID) (*Rule, error) {
	return f.rule, f.deactivateRuleErr
}

func (f *fakeHandlerService) ListPromoCodes(context.Context, uuid.UUID) ([]PromoCode, error) {
	return f.promos, nil
}

func (f *fakeHandlerService) CreatePromoCode(_ context.Context, _ uuid.UUID, input PromoInput) (*PromoCode, error) {
	f.promoInput = input
	return f.promo, f.createPromoErr
}

func (f *fakeHandlerService) UpdatePromoCode(context.Context, uuid.UUID, uuid.UUID, PromoUpdate) (*PromoCode, error) {
	return f.promo, f.updatePromoErr
}

func (f *fakeHandlerService) DeactivatePromoCode(context.Context, uuid.UUID, uuid.UUID) (*PromoCode, error) {
	return f.promo, f.deactivatePromoErr
}

func (f *fakeHandlerService) GetLoyaltySettings(context.Context, uuid.UUID) (LoyaltySettings, error) {
	return f.settings, nil
}

func (f *fakeHandlerService) UpdateLoyaltySettings(_ context.Context, _ uuid.UUID, input LoyaltySettingsUpdate) (*LoyaltySettings, error) {
	f.loyaltyInput = input
	return &f.settings, f.updateLoyaltyErr
}

func runPricingHandler(t *testing.T, fn gin.HandlerFunc, method, target, body string, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	paramID := id.String()
	if id == uuid.Nil {
		paramID = "not-a-uuid"
	}
	c.Params = gin.Params{{Key: "id", Value: paramID}}
	c.Set(middleware.ContextBusinessIDKey, uuid.NewString())
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	fn(c)
	return w
}

func TestHandlerRuleRoutes(t *testing.T) {
	id := uuid.New()
	productID := uuid.New()
	svc := &fakeHandlerService{rule: &Rule{ID: id, Name: "Bulk"}}
	h := NewHandler(svc)

	w := runPricingHandler(t, h.CreateRule, http.MethodPost, "/", `{
		"name":"Bulk","scope":"product","product_id":"`+productID.String()+`",
		"min_quantity":5,"discount_type":"percent","value":1000,"priority":2
	}`, id)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", w.Code, w.Body.String())
	}
	if svc.ruleInput.MinQuantity != 5 || svc.ruleInput.Value != 1000 || svc.ruleInput.Priority != 2 || svc.productID == nil || *svc.productID != productID {
		t.Fatalf("rule input = %+v", svc.ruleInput)
	}

	w = runPricingHandler(t, h.CreateRule, http.MethodPost, "/", `{"name":"x","scope":"product","product_id":"nope","min_quantity":1,"discount_type":"fixed","value":10}`, id)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad product id status = %d", w.Code)
	}
	svc.createRuleErr = errors.Join(ErrInvalidRule, errors.New("value must be positive"))
	w = runPricingHandler(t, h.CreateRule, http.MethodPost, "/", `{"name":"x","scope":"all","min_quantity":1,"discount_type":"fixed","value":10}`, id)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid rule status = %d", w.Code)
	}

	w = runPricingHandler(t, h.UpdateRule, http.MethodPatch, "/", `{"priority":3}`, id)
	if w.Code != http.StatusOK {
		t.Fatalf("update status = %d", w.Code)
	}
	svc.updateRuleErr = ErrNotFound
	w = runPricingHandler(t, h.UpdateRule, http.MethodPatch, "/", `{"priority":3}`, id)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing update status = %d", w.Code)
	}
	w = runPricingHandler(t, h.UpdateRule, http.MethodPatch, "/", `{"priority":3}`, uuid.Nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad id status = %d", w.Code)
	}

	w = runPricingHandler(t, h.DeactivateRule, http.MethodDelete, "/", "", id)
	if w.Code != http.StatusOK {
		t.Fatalf("deactivate status = %d", w.Code)
	}
	svc.deactivateRuleErr = ErrNotFound
	w = runPricingHandler(t, h.DeactivateRule, http.MethodDelete, "/", "", id)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing deactivate status = %d", w.Code)
	}

	svc.listRulesErr = errors.New("db down")
	w = runPricingHandler(t, h.ListRules, http.MethodGet, "/", "", id)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("list error status = %d", w.Code)
	}
}

func TestHandlerPromoRoutes(t *testing.T) {
	id := uuid.New()
	svc := &fakeHandlerService{promo: &PromoCode{ID: id, Code: testPromoCode}}
	h := NewHandler(svc)

	w := runPricingHandler(t, h.CreatePromoCode, http.MethodPost, "/", `{
		"code":"save10","discount_type":"percent","value":1000,
		"starts_at":"2026-01-01T00:00:00Z","ends_at":"2026-12-31T23:59:59Z","max_uses":5
	}`, id)
	if w.Code != http.StatusCreated {
		t.Fatalf("create promo status = %d body=%s", w.Code, w.Body.String())
	}
	if svc.promoInput.StartsAt == nil || svc.promoInput.EndsAt == nil || svc.promoInput.MaxUses != 5 {
		t.Fatalf("promo input = %+v", svc.promoInput)
	}

	w = runPricingHandler(t, h.CreatePromoCode, http.MethodPost, "/", `{"code":"X","discount_type":"fixed","value":1,"starts_at":"not-a-date"}`, id)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad starts_at status = %d", w.Code)
	}
	svc.createPromoErr = ErrPromoCodeExists
	w = runPricingHandler(t, h.CreatePromoCode, http.MethodPost, "/", `{"code":"SAVE10","discount_type":"fixed","value":10}`, id)
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate promo status = %d", w.Code)
	}
	svc.createPromoErr = ErrInvalidPromoCode
	w = runPricingHandler(t, h.CreatePromoCode, http.MethodPost, "/", `{"code":"BAD","discount_type":"fixed","value":10}`, id)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid promo status = %d", w.Code)
	}

	w = runPricingHandler(t, h.UpdatePromoCode, http.MethodPatch, "/", `{"active":false,"ends_at":null}`, id)
	if w.Code != http.StatusOK {
		t.Fatalf("update promo status = %d", w.Code)
	}
	svc.updatePromoErr = ErrNotFound
	w = runPricingHandler(t, h.UpdatePromoCode, http.MethodPatch, "/", `{"active":true}`, id)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing promo status = %d", w.Code)
	}
	w = runPricingHandler(t, h.DeactivatePromoCode, http.MethodDelete, "/", "", uuid.Nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("bad promo id status = %d", w.Code)
	}
	w = runPricingHandler(t, h.ListPromoCodes, http.MethodGet, "/", "", id)
	if w.Code != http.StatusOK {
		t.Fatalf("list promos status = %d", w.Code)
	}
}

func TestHandlerLoyaltySettingsRoutes(t *testing.T) {
	svc := &fakeHandlerService{settings: DefaultLoyaltySettings(uuid.New())}
	h := NewHandler(svc)
	id := uuid.New()

	w := runPricingHandler(t, h.GetLoyaltySettings, http.MethodGet, "/", "", id)
	if w.Code != http.StatusOK {
		t.Fatalf("get loyalty status = %d", w.Code)
	}
	w = runPricingHandler(t, h.UpdateLoyaltySettings, http.MethodPatch, "/", `{"enabled":true,"point_value_cents":50,"max_redeem_percent":25}`, id)
	if w.Code != http.StatusOK {
		t.Fatalf("patch loyalty status = %d body=%s", w.Code, w.Body.String())
	}
	if svc.loyaltyInput.Enabled == nil || !*svc.loyaltyInput.Enabled || svc.loyaltyInput.PointValueCents == nil || *svc.loyaltyInput.PointValueCents != 50 {
		t.Fatalf("loyalty input = %+v", svc.loyaltyInput)
	}
	svc.updateLoyaltyErr = ErrInvalidLoyaltySettings
	w = runPricingHandler(t, h.UpdateLoyaltySettings, http.MethodPatch, "/", `{"max_redeem_percent":101}`, id)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid loyalty status = %d", w.Code)
	}
}
