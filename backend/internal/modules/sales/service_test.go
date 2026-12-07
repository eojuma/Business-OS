package sales

import (
	"testing"

	"github.com/google/uuid"
)

type fakeSaleRepository struct {
	created *Sale
	items   []SaleLineItem
}

func (r *fakeSaleRepository) CreateSale(sale *Sale, lineItems []SaleLineItem, _ InventoryMover, _ CustomerCharger) error {
	r.created = sale
	r.items = lineItems
	return nil
}

func (r *fakeSaleRepository) FindByID(_, _ uuid.UUID) (*Sale, error) { return nil, nil }

func (r *fakeSaleRepository) List(_ uuid.UUID) ([]Sale, error) { return nil, nil }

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
