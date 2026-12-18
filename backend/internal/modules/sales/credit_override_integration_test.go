package sales

import (
	"errors"
	"testing"

	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/products"
)

func TestCreditSaleHonoursHoldAndOverride(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)

	product := &products.Product{BusinessID: businessID, Name: "Credit Product", Unit: "unit", Price: 1000}
	customer := &customers.Customer{BusinessID: businessID, Name: "Held Customer", CreditLimit: 1_000_000, CreditHold: true}
	for _, row := range []any{product, customer} {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}

	customerCharger := customers.NewService(customers.NewRepository(db))
	items := []SaleLineItem{{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, Subtotal: 1000}}

	held := &Sale{BusinessID: businessID, CustomerID: &customer.ID, SaleType: SaleTypeCredit, TotalAmount: 1000}
	if err := NewRepository(db).CreateSale(held, items, noopInventory{}, customerCharger, nil); !errors.Is(err, customers.ErrCreditHold) {
		t.Fatalf("held sale err = %v, want ErrCreditHold", err)
	}

	overrideItems := []SaleLineItem{{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, Subtotal: 1000}}
	allowed := &Sale{
		BusinessID: businessID, CustomerID: &customer.ID, SaleType: SaleTypeCredit,
		TotalAmount: 1000, AllowCreditOverride: true,
	}
	if err := NewRepository(db).CreateSale(allowed, overrideItems, noopInventory{}, customerCharger, nil); err != nil {
		t.Fatalf("override sale should succeed: %v", err)
	}
}
