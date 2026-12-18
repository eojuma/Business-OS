package sales

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func TestParseSaleDate(t *testing.T) {
	dateOnly, err := parseSaleDate("2026-11-30")
	if err != nil {
		t.Fatalf("parse date-only: %v", err)
	}
	wantEndOfDay := time.Date(2026, 11, 30, 23, 59, 59, 999999999, time.UTC)
	if !dateOnly.Equal(wantEndOfDay) {
		t.Fatalf("date-only = %s, want %s", dateOnly, wantEndOfDay)
	}

	timestamp, err := parseSaleDate("2026-11-30T12:00:00Z")
	if err != nil {
		t.Fatalf("parse timestamp: %v", err)
	}
	if !timestamp.Equal(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("timestamp = %s", timestamp)
	}

	if _, err := parseSaleDate("not-a-date"); err == nil {
		t.Fatal("expected an invalid date to fail")
	}
}

type fakeSaleService struct {
	convertErr   error
	statusErr    error
	listErr      error
	createErr    error
	previewErr   error
	createInput  CreateSaleInput
	previewInput CreateSaleInput
	converted    *Sale
	listFilter   ListFilter
	returnErr    error
	returns      []Return
	returnByID   *Return
	quote        *pricing.Quote
}

func (f *fakeSaleService) CreateSale(input CreateSaleInput) (*Sale, error) {
	f.createInput = input
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &Sale{ID: uuid.New()}, nil
}
func (f *fakeSaleService) Preview(input CreateSaleInput) (*pricing.Quote, error) {
	f.previewInput = input
	if f.previewErr != nil {
		return nil, f.previewErr
	}
	if f.quote != nil {
		return f.quote, nil
	}
	return &pricing.Quote{}, nil
}
func (f *fakeSaleService) Get(uuid.UUID, uuid.UUID) (*Sale, error) { return nil, nil }
func (f *fakeSaleService) List(_ uuid.UUID, filter ListFilter) ([]Sale, error) {
	f.listFilter = filter
	return nil, f.listErr
}
func (f *fakeSaleService) ConvertQuotation(_, _ uuid.UUID, _ ConvertInput) (*Sale, error) {
	if f.convertErr != nil {
		return nil, f.convertErr
	}
	return f.converted, nil
}
func (f *fakeSaleService) UpdateQuotationStatus(_, _ uuid.UUID, _ QuotationStatus) (*Sale, error) {
	return nil, f.statusErr
}

func (f *fakeSaleService) CreateReturn(_, _ uuid.UUID, _ CreateReturnInput) (*Return, error) {
	if f.returnErr != nil {
		return nil, f.returnErr
	}
	return &Return{}, nil
}

func (f *fakeSaleService) ListReturns(_ uuid.UUID, _ *uuid.UUID) ([]Return, error) {
	return f.returns, f.returnErr
}

func (f *fakeSaleService) GetReturn(_, _ uuid.UUID) (*Return, error) {
	if f.returnErr != nil {
		return nil, f.returnErr
	}
	return f.returnByID, nil
}

func runSaleHandler(t *testing.T, handler gin.HandlerFunc, method, target, body string, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Params = gin.Params{{Key: "id", Value: id.String()}}
	c.Set(middleware.ContextBusinessIDKey, uuid.NewString())
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	handler(c)
	return w
}

func TestHandlerConvertMapsErrors(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{ErrQuotationNotFound, http.StatusNotFound},
		{ErrAlreadyConverted, http.StatusConflict},
		{ErrQuotationExpired, http.StatusConflict},
		{ErrNotAQuotation, http.StatusBadRequest},
		{ErrCreditNeedsCustomer, http.StatusBadRequest},
	}
	for _, tc := range cases {
		h := NewHandler(&fakeSaleService{convertErr: tc.err})
		w := runSaleHandler(t, h.Convert, http.MethodPost, "/", `{"sale_type":"credit"}`, uuid.New())
		if w.Code != tc.want {
			t.Fatalf("%v: status = %d, want %d", tc.err, w.Code, tc.want)
		}
	}
}

func TestHandlerConvertSuccess(t *testing.T) {
	h := NewHandler(&fakeSaleService{converted: &Sale{}})
	w := runSaleHandler(t, h.Convert, http.MethodPost, "/", `{"sale_type":"cash"}`, uuid.New())
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.Code)
	}
}

func TestHandlerUpdateStatusMapsErrors(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{ErrQuotationNotFound, http.StatusNotFound},
		{ErrAlreadyConverted, http.StatusConflict},
		{ErrInvalidStatusTransition, http.StatusBadRequest},
	}
	for _, tc := range cases {
		h := NewHandler(&fakeSaleService{statusErr: tc.err})
		w := runSaleHandler(t, h.UpdateStatus, http.MethodPatch, "/", `{"status":"sent"}`, uuid.New())
		if w.Code != tc.want {
			t.Fatalf("%v: status = %d, want %d", tc.err, w.Code, tc.want)
		}
	}
}

func TestHandlerListRejectsInvalidFilter(t *testing.T) {
	h := NewHandler(&fakeSaleService{listErr: ErrInvalidStatusFilter})
	w := runSaleHandler(t, h.List, http.MethodGet, "/?status=pending", "", uuid.New())
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestHandlerListPassesFilter(t *testing.T) {
	svc := &fakeSaleService{}
	h := NewHandler(svc)
	w := runSaleHandler(t, h.List, http.MethodGet, "/?type=quotation&status=sent", "", uuid.New())
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if svc.listFilter.SaleType != SaleTypeQuotation || svc.listFilter.Status != QuotationSent {
		t.Fatalf("filter = %+v, want quotation/sent", svc.listFilter)
	}
}

func TestHandlerCreateReturnMapsErrors(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{ErrNotReturnableSale, http.StatusNotFound},
		{ErrOverReturn, http.StatusBadRequest},
		{ErrInvalidRefundMethod, http.StatusBadRequest},
		{ErrCreditNoteExceedsBalance, http.StatusBadRequest},
	}
	for _, tc := range cases {
		h := NewHandler(&fakeSaleService{returnErr: tc.err})
		w := runSaleHandler(t, h.CreateReturn, http.MethodPost, "/",
			`{"refund_method":"cash","items":[{"sale_line_item_id":"`+uuid.NewString()+`","quantity":1}]}`, uuid.New())
		if w.Code != tc.want {
			t.Fatalf("%v: status = %d, want %d", tc.err, w.Code, tc.want)
		}
	}
}

func TestHandlerCreateReturnSuccess(t *testing.T) {
	h := NewHandler(&fakeSaleService{})
	w := runSaleHandler(t, h.CreateReturn, http.MethodPost, "/",
		`{"refund_method":"cash","items":[{"sale_line_item_id":"`+uuid.NewString()+`","quantity":1}]}`, uuid.New())
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.Code)
	}
}

func TestHandlerGetReturnNotFound(t *testing.T) {
	h := NewHandler(&fakeSaleService{returnErr: ErrReturnNotFound})
	w := runSaleHandler(t, h.GetReturn, http.MethodGet, "/", "", uuid.New())
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
}

func TestHandlerListReturnsOK(t *testing.T) {
	h := NewHandler(&fakeSaleService{returns: []Return{{}}})
	w := runSaleHandler(t, h.ListReturns, http.MethodGet, "/", "", uuid.New())
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestHandlerCreateParsesPricingFields(t *testing.T) {
	productID := uuid.New()
	customerID := uuid.New()
	svc := &fakeSaleService{}
	h := NewHandler(svc)
	body := `{"sale_type":"cash","customer_id":"` + customerID.String() +
		`","discount":100,"promo_code":" save10 ","loyalty_points":20,"items":[{"product_id":"` +
		productID.String() + `","quantity":2}]}`
	w := runSaleHandler(t, h.Create, http.MethodPost, "/", body, uuid.New())
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if svc.createInput.PromoCode != " save10 " || svc.createInput.LoyaltyPoints != 20 ||
		svc.createInput.Discount != 100 || svc.createInput.CustomerID == nil ||
		*svc.createInput.CustomerID != customerID {
		t.Fatalf("create input = %+v", svc.createInput)
	}
	if len(svc.createInput.Items) != 1 || svc.createInput.Items[0].Quantity != 2 ||
		svc.createInput.Items[0].ProductID != productID {
		t.Fatalf("items = %+v", svc.createInput.Items)
	}
}

func TestHandlerPreviewRoutesAndErrors(t *testing.T) {
	productID := uuid.New()
	svc := &fakeSaleService{quote: &pricing.Quote{
		Total: 900, Messages: []string{"Promo code NOPE was not found."},
	}}
	h := NewHandler(svc)
	body := `{"sale_type":"cash","discount":50,"promo_code":"NOPE","loyalty_points":10,"items":[{"product_id":"` +
		productID.String() + `","quantity":1}]}`
	w := runSaleHandler(t, h.Preview, http.MethodPost, "/", body, uuid.New())
	if w.Code != http.StatusOK {
		t.Fatalf("preview status = %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Promo code NOPE was not found.") {
		t.Fatalf("preview body = %s", w.Body.String())
	}
	if svc.previewInput.Discount != 50 || svc.previewInput.PromoCode != "NOPE" || svc.previewInput.LoyaltyPoints != 10 {
		t.Fatalf("preview input = %+v", svc.previewInput)
	}

	svc.previewErr = ErrEmptySale
	w = runSaleHandler(t, h.Preview, http.MethodPost, "/", body, uuid.New())
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty preview status = %d, want 400", w.Code)
	}
}

func TestHandlerCreateMapsPricingErrors(t *testing.T) {
	productID := uuid.New()
	body := `{"sale_type":"cash","items":[{"product_id":"` + productID.String() + `","quantity":1}]}`
	cases := []struct {
		err  error
		want int
	}{
		{&PricingError{Messages: []string{"bad promo"}}, http.StatusBadRequest},
		{pricing.ErrPromoExhausted, http.StatusConflict},
		{pricing.ErrInsufficientLoyaltyPoints, http.StatusConflict},
	}
	for _, tc := range cases {
		h := NewHandler(&fakeSaleService{createErr: tc.err})
		w := runSaleHandler(t, h.Create, http.MethodPost, "/", body, uuid.New())
		if w.Code != tc.want {
			t.Fatalf("%v: status = %d, want %d", tc.err, w.Code, tc.want)
		}
	}
}
