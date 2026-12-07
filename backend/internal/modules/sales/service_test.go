package sales

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeSaleRepository struct {
	created         *Sale
	items           []SaleLineItem
	convertedTarget SaleType
	convertedDue    *time.Time
	convertErr      error
	statusTarget    QuotationStatus
	statusErr       error
}

func (r *fakeSaleRepository) CreateSale(sale *Sale, lineItems []SaleLineItem, _ InventoryMover, _ CustomerCharger) error {
	r.created = sale
	r.items = lineItems
	return nil
}

func (r *fakeSaleRepository) FindByID(_, _ uuid.UUID) (*Sale, error) { return nil, nil }

func (r *fakeSaleRepository) List(_ uuid.UUID, _ ListFilter) ([]Sale, error) { return nil, nil }

func (r *fakeSaleRepository) ConvertQuotation(_, _ uuid.UUID, target SaleType, due *time.Time, _ InventoryMover, _ CustomerCharger) (*Sale, error) {
	r.convertedTarget = target
	r.convertedDue = due
	if r.convertErr != nil {
		return nil, r.convertErr
	}
	return &Sale{SaleType: target}, nil
}

func (r *fakeSaleRepository) UpdateQuotationStatus(_, _ uuid.UUID, status QuotationStatus) (*Sale, error) {
	r.statusTarget = status
	if r.statusErr != nil {
		return nil, r.statusErr
	}
	return &Sale{Status: &status}, nil
}

type fakeProductLookup struct {
	names map[uuid.UUID]string
}

func (f fakeProductLookup) GetPricing(_, productID uuid.UUID) (string, int64, int64, error) {
	return f.names[productID], 1000, 500, nil
}

func TestCreateSaleIncludesProductNameAndQuantity(t *testing.T) {
	businessID := uuid.New()
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{
		names: map[uuid.UUID]string{productID: "Cement"},
	}, nil, nil, nil)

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
	if item.ProductName != "Cement" {
		t.Fatalf("product_name = %q, want Cement", item.ProductName)
	}
	if item.Quantity != 3 {
		t.Fatalf("quantity = %d, want 3", item.Quantity)
	}
}

func TestCreateSaleQuotationDefaultsLifecycle(t *testing.T) {
	productID := uuid.New()
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{names: map[uuid.UUID]string{productID: "Cement"}}, nil, nil, nil)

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
	service := NewService(repo, nil, fakeProductLookup{names: map[uuid.UUID]string{productID: "Hammer"}}, nil, nil, nil)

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
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil)

	if _, err := service.ConvertQuotation(uuid.New(), uuid.New(), ConvertInput{}); err != nil {
		t.Fatalf("ConvertQuotation failed: %v", err)
	}
	if repo.convertedTarget != SaleTypeCredit {
		t.Fatalf("target = %q, want credit", repo.convertedTarget)
	}
}

func TestConvertQuotationRejectsInvalidTarget(t *testing.T) {
	service := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil)
	if _, err := service.ConvertQuotation(uuid.New(), uuid.New(), ConvertInput{SaleType: SaleTypeQuotation}); !errors.Is(err, ErrInvalidSaleType) {
		t.Fatalf("err = %v, want ErrInvalidSaleType", err)
	}
}

func TestConvertQuotationPropagatesRepoErrors(t *testing.T) {
	repo := &fakeSaleRepository{convertErr: ErrQuotationExpired}
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil)
	if _, err := service.ConvertQuotation(uuid.New(), uuid.New(), ConvertInput{}); !errors.Is(err, ErrQuotationExpired) {
		t.Fatalf("err = %v, want ErrQuotationExpired", err)
	}
}

func TestUpdateQuotationStatusRejectsExpired(t *testing.T) {
	service := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil)
	if _, err := service.UpdateQuotationStatus(uuid.New(), uuid.New(), QuotationExpired); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf("err = %v, want ErrInvalidStatusTransition", err)
	}
}

func TestUpdateQuotationStatusPassesThrough(t *testing.T) {
	repo := &fakeSaleRepository{}
	service := NewService(repo, nil, fakeProductLookup{}, nil, nil, nil)
	if _, err := service.UpdateQuotationStatus(uuid.New(), uuid.New(), QuotationSent); err != nil {
		t.Fatalf("UpdateQuotationStatus failed: %v", err)
	}
	if repo.statusTarget != QuotationSent {
		t.Fatalf("status = %q, want sent", repo.statusTarget)
	}
}

func TestListClientValidatesFilters(t *testing.T) {
	service := NewService(&fakeSaleRepository{}, nil, fakeProductLookup{}, nil, nil, nil)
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
