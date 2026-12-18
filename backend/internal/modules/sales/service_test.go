package sales

import (
	"errors"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/products"
	"github.com/google/uuid"
)

const testProductName = "Cement"

type fakeSaleRepository struct {
	created         *Sale
	items           []SaleLineItem
	convertedTarget SaleType
	convertedDue    *time.Time
	convertErr      error
	statusTarget    QuotationStatus
	statusErr       error
	hook            CommitHook
	convertedSale   *Sale
	returned        *Return
	returnErr       error
	returns         []Return
	listReturnErr   error
	returnByID      *Return
	getReturnErr    error
}

func (r *fakeSaleRepository) CreateSale(sale *Sale, lineItems []SaleLineItem, _ InventoryMover, _ CustomerCharger, hook CommitHook) error {
	r.created = sale
	r.items = lineItems
	r.hook = hook
	return nil
}

func (r *fakeSaleRepository) FindByID(_, _ uuid.UUID) (*Sale, error) { return nil, nil }

func (r *fakeSaleRepository) List(_ uuid.UUID, _ ListFilter) ([]Sale, error) { return nil, nil }

func (r *fakeSaleRepository) ConvertQuotation(_, _ uuid.UUID, target SaleType, due *time.Time, _ bool, _ InventoryMover, _ CustomerCharger, hook CommitHook) (*Sale, error) {
	r.convertedTarget = target
	r.convertedDue = due
	r.hook = hook
	if r.convertErr != nil {
		return nil, r.convertErr
	}
	r.convertedSale = &Sale{SaleType: target}
	return r.convertedSale, nil
}

func (r *fakeSaleRepository) UpdateQuotationStatus(_, _ uuid.UUID, status QuotationStatus) (*Sale, error) {
	r.statusTarget = status
	if r.statusErr != nil {
		return nil, r.statusErr
	}
	return &Sale{Status: &status}, nil
}

func (r *fakeSaleRepository) CreateReturn(ret *Return, _ []ReturnLineInput, _ InventoryMover, _ CustomerCharger) error {
	r.created = nil
	r.returned = ret
	return r.returnErr
}

func (r *fakeSaleRepository) ListReturns(_ uuid.UUID, _ *uuid.UUID) ([]Return, error) {
	return r.returns, r.listReturnErr
}

func (r *fakeSaleRepository) GetReturn(_, _ uuid.UUID) (*Return, error) {
	return r.returnByID, r.getReturnErr
}

type fakeProductLookup struct {
	names  map[uuid.UUID]string
	prices map[uuid.UUID]products.Pricing
}

func (f fakeProductLookup) GetPricing(_, productID uuid.UUID) (products.Pricing, error) {
	if pricing, ok := f.prices[productID]; ok {
		return pricing, nil
	}
	return products.Pricing{Name: f.names[productID], Price: 1000, CostPrice: 500}, nil
}

func TestCreateSaleSnapshotsExclusiveTax(t *testing.T) {
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{prices: map[uuid.UUID]products.Pricing{
		productID: {Name: testProductName, Price: 1000, CostPrice: 600, TaxName: "VAT 16%", TaxRateBps: 1600},
	}}, nil, nil, nil, nil)

	sale, err := service.CreateSale(CreateSaleInput{
		BusinessID: uuid.New(),
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if sale.TotalAmount != 1160 || sale.TaxAmount != 160 {
		t.Fatalf("sale total/tax = %d/%d, want 1160/160", sale.TotalAmount, sale.TaxAmount)
	}
	line := sale.LineItems[0]
	if line.Subtotal != 1160 || line.NetAmount != 1000 || line.TaxAmount != 160 {
		t.Fatalf("line = %+v", line)
	}
}

func TestCreateSaleSnapshotsInclusiveTax(t *testing.T) {
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{prices: map[uuid.UUID]products.Pricing{
		productID: {Name: testProductName, Price: 1160, CostPrice: 600, TaxName: "VAT 16%", TaxRateBps: 1600, PriceIncludesTax: true},
	}}, nil, nil, nil, nil)

	sale, err := service.CreateSale(CreateSaleInput{
		BusinessID: uuid.New(),
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if sale.TotalAmount != 1160 || sale.TaxAmount != 160 {
		t.Fatalf("sale total/tax = %d/%d, want 1160/160", sale.TotalAmount, sale.TaxAmount)
	}
	line := sale.LineItems[0]
	if line.Subtotal != 1160 || line.NetAmount != 1000 || line.TaxAmount != 160 || !line.TaxInclusive {
		t.Fatalf("line = %+v", line)
	}
}

func TestCreateSaleIncludesProductNameAndQuantity(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{
		names: map[uuid.UUID]string{productID: testProductName},
	}, nil, nil, nil, nil)

	sale, err := service.CreateSale(CreateSaleInput{
		BusinessID: businessID,
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 3}},
	})
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if len(sale.LineItems) != 1 {
		t.Fatalf("line items = %d, want 1", len(sale.LineItems))
	}
	item := sale.LineItems[0]
	if item.ProductName != testProductName {
		t.Fatalf("product_name = %q, want Cement", item.ProductName)
	}
	if item.Quantity != 3 {
		t.Fatalf("quantity = %d, want 3", item.Quantity)
	}
}

func TestCreateSaleQuotationDefaultsLifecycle(t *testing.T) {
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{names: map[uuid.UUID]string{productID: testProductName}}, nil, nil, nil, nil)

	sale, err := service.CreateSale(CreateSaleInput{
		BusinessID: uuid.New(),
		SaleType:   SaleTypeQuotation,
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if sale.Status == nil || *sale.Status != QuotationDraft {
		t.Fatalf("status = %v, want draft", sale.Status)
	}
	if sale.ValidUntil == nil || sale.ValidUntil.Before(time.Now().AddDate(0, 0, 13)) {
		t.Fatalf("valid_until = %v, want about 14 days out", sale.ValidUntil)
	}
}

func TestCreateSaleCashHasNoQuotationStatus(t *testing.T) {
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{names: map[uuid.UUID]string{productID: "Hammer"}}, nil, nil, nil, nil)

	sale, err := service.CreateSale(CreateSaleInput{
		BusinessID: uuid.New(),
		Items:      []SaleItemInput{{ProductID: productID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateSale failed: %v", err)
	}
	if sale.Status != nil || sale.ValidUntil != nil {
		t.Fatalf("cash sale must not carry quotation fields: %+v", sale)
	}
}

func TestConvertQuotationDefaultsToCredit(t *testing.T) {
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil, nil)

	if _, err := service.ConvertQuotation(uuid.New(), uuid.New(), ConvertInput{}); err != nil {
		t.Fatalf("ConvertQuotation failed: %v", err)
	}
	if repo.convertedTarget != SaleTypeCredit {
		t.Fatalf("target = %q, want credit", repo.convertedTarget)
	}
}

func TestConvertQuotationRejectsInvalidTarget(t *testing.T) {
	service := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil, nil)
	if _, err := service.ConvertQuotation(uuid.New(), uuid.New(), ConvertInput{SaleType: SaleTypeQuotation}); !errors.Is(err, ErrInvalidSaleType) {
		t.Fatalf("err = %v, want ErrInvalidSaleType", err)
	}
}

func TestConvertQuotationPropagatesRepoErrors(t *testing.T) {
	repo := &fakeSaleRepository{convertErr: ErrQuotationExpired}
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil, nil)
	if _, err := service.ConvertQuotation(uuid.New(), uuid.New(), ConvertInput{}); !errors.Is(err, ErrQuotationExpired) {
		t.Fatalf("err = %v, want ErrQuotationExpired", err)
	}
}

func TestUpdateQuotationStatusRejectsExpired(t *testing.T) {
	service := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil, nil)
	if _, err := service.UpdateQuotationStatus(uuid.New(), uuid.New(), QuotationExpired); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf("err = %v, want ErrInvalidStatusTransition", err)
	}
}

func TestUpdateQuotationStatusPassesThrough(t *testing.T) {
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil, nil)
	if _, err := service.UpdateQuotationStatus(uuid.New(), uuid.New(), QuotationSent); err != nil {
		t.Fatalf("UpdateQuotationStatus failed: %v", err)
	}
	if repo.statusTarget != QuotationSent {
		t.Fatalf("status = %q, want sent", repo.statusTarget)
	}
}

func TestListClientValidatesFilters(t *testing.T) {
	service := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil, nil)
	if _, err := service.List(uuid.New(), ListFilter{SaleType: "barter"}); !errors.Is(err, ErrInvalidSaleType) {
		t.Fatalf("err = %v, want ErrInvalidSaleType", err)
	}
	if _, err := service.List(uuid.New(), ListFilter{Status: "pending"}); !errors.Is(err, ErrInvalidStatusFilter) {
		t.Fatalf("err = %v, want ErrInvalidStatusFilter", err)
	}
}

func TestEffectiveStatusAt(t *testing.T) {
	now := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	draft := QuotationDraft
	sent := QuotationSent
	accepted := QuotationAccepted
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	cases := []struct {
		name string
		sale Sale
		want string
	}{
		{"cash has empty status", Sale{SaleType: SaleTypeCash}, ""},
		{"draft before validity", Sale{SaleType: SaleTypeQuotation, Status: &draft, ValidUntil: &future}, "draft"},
		{"draft past validity is expired", Sale{SaleType: SaleTypeQuotation, Status: &draft, ValidUntil: &past}, "expired"},
		{"sent past validity is expired", Sale{SaleType: SaleTypeQuotation, Status: &sent, ValidUntil: &past}, "expired"},
		{"accepted never expires", Sale{SaleType: SaleTypeQuotation, Status: &accepted, ValidUntil: &past}, "accepted"},
	}
	for _, tc := range cases {
		if got := tc.sale.EffectiveStatusAt(now); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestValidQuotationTransition(t *testing.T) {
	cases := []struct {
		from, to QuotationStatus
		want     bool
	}{
		{QuotationDraft, QuotationSent, true},
		{QuotationSent, QuotationAccepted, true},
		{QuotationDraft, QuotationAccepted, false},
		{QuotationSent, QuotationDraft, false},
		{QuotationAccepted, QuotationSent, false},
	}
	for _, tc := range cases {
		if got := validQuotationTransition(tc.from, tc.to); got != tc.want {
			t.Fatalf("validQuotationTransition(%q,%q)=%t, want %t", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestProratedRefundAmount(t *testing.T) {
	cases := []struct {
		name                      string
		discount, subtotal, gross int64
		want                      int64
	}{
		{"no discount", 0, 2000, 500, 500},
		{"ten percent", 200, 2000, 500, 450},
		{"rounds", 100, 300, 100, 67},
		{"zero subtotal", 100, 0, 250, 250},
	}
	for _, tc := range cases {
		if got := proratedRefundAmount(tc.discount, tc.subtotal, tc.gross); got != tc.want {
			t.Fatalf("%s: got %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestCreateReturnRejectsInvalidMethod(t *testing.T) {
	svc := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil, nil)
	_, err := svc.CreateReturn(uuid.New(), uuid.New(), CreateReturnInput{
		RefundMethod: "voucher",
		Items:        []ReturnLineInput{{SaleLineItemID: uuid.New(), Quantity: 1}},
	})
	if !errors.Is(err, ErrInvalidRefundMethod) {
		t.Fatalf("err = %v, want ErrInvalidRefundMethod", err)
	}
}

func TestCreateReturnRejectsEmptyItems(t *testing.T) {
	svc := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil, nil)
	_, err := svc.CreateReturn(uuid.New(), uuid.New(), CreateReturnInput{RefundMethod: RefundCash})
	if !errors.Is(err, ErrInvalidReturnItem) {
		t.Fatalf("err = %v, want ErrInvalidReturnItem", err)
	}
}

func TestCreateReturnPassesInputsToRepo(t *testing.T) {
	repo := &fakeSaleRepository{}
	svc := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil, nil)
	saleID, businessID := uuid.New(), uuid.New()

	ret, err := svc.CreateReturn(saleID, businessID, CreateReturnInput{
		RefundMethod: RefundCash,
		Restock:      true,
		Note:         "damaged",
		Items:        []ReturnLineInput{{SaleLineItemID: uuid.New(), Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateReturn failed: %v", err)
	}
	if repo.returned != ret {
		t.Fatal("expected repository to receive the return")
	}
	if ret.SaleID != saleID || ret.BusinessID != businessID || ret.RefundMethod != RefundCash || !ret.Restock {
		t.Fatalf("return = %+v", ret)
	}
}

func TestCreateReturnPropagatesRepoError(t *testing.T) {
	repo := &fakeSaleRepository{returnErr: ErrOverReturn}
	svc := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil, nil)
	_, err := svc.CreateReturn(uuid.New(), uuid.New(), CreateReturnInput{
		RefundMethod: RefundCash,
		Items:        []ReturnLineInput{{SaleLineItemID: uuid.New(), Quantity: 99}},
	})
	if !errors.Is(err, ErrOverReturn) {
		t.Fatalf("err = %v, want ErrOverReturn", err)
	}
}
