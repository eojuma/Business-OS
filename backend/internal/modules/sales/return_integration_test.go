package sales

import (
	"errors"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/analytics"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/finance"
	"github.com/businessos/backend/internal/modules/inventory"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func seedReturnSale(t *testing.T, db *gorm.DB, businessID uuid.UUID, discount int64) (*Sale, []SaleLineItem, uuid.UUID, uuid.UUID) {
	t.Helper()
	product := &products.Product{BusinessID: businessID, Name: "Return Product", Unit: "unit", Price: 1000}
	customer := &customers.Customer{BusinessID: businessID, Name: "Return Customer", CreditLimit: 1_000_000, Balance: 500}
	for _, row := range []any{product, customer} {
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("seed row: %v", err)
		}
	}

	sale := &Sale{BusinessID: businessID, CustomerID: &customer.ID, SaleType: SaleTypeCash, Discount: discount, TotalAmount: 2000 - discount}
	items := []SaleLineItem{
		{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, UnitCost: 400, Subtotal: 1000},
		{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, UnitCost: 400, Subtotal: 1000},
	}
	if err := NewRepository(db).CreateSale(sale, items, noopInventory{}, noopCustomerCharger{}, nil); err != nil {
		t.Fatalf("create sale: %v", err)
	}
	return sale, items, product.ID, customer.ID
}

func TestRepositoryCreateReturnCashRestockAndOverReturn(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	sale, items, productID, _ := seedReturnSale(t, db, businessID, 100)

	ret := &Return{BusinessID: businessID, SaleID: sale.ID, RefundMethod: RefundCash, Restock: true}
	err := NewRepository(db).CreateReturn(ret, []ReturnLineInput{{SaleLineItemID: items[0].ID, Quantity: 1}},
		inventory.NewRepository(db), customers.NewService(customers.NewRepository(db)))
	if err != nil {
		t.Fatalf("create return: %v", err)
	}
	// gross 1000, prorated discount 100*1000/2000 = 50, refund 950.
	if ret.RefundAmount != 950 || ret.CostAmount != 400 {
		t.Fatalf("refund=%d cost=%d, want 950/400", ret.RefundAmount, ret.CostAmount)
	}
	if ret.Status != "completed" {
		t.Fatalf("status = %q, want completed", ret.Status)
	}

	var returnedQty int64
	if err := db.Table("sale_line_items").Select("returned_qty").Where("id = ?", items[0].ID).Scan(&returnedQty).Error; err != nil {
		t.Fatalf("load returned qty: %v", err)
	}
	if returnedQty != 1 {
		t.Fatalf("returned_qty = %d, want 1", returnedQty)
	}

	var stock int64
	if err := db.Table("stock_levels").Select("quantity").Where("business_id = ? AND product_id = ?", businessID, productID).Scan(&stock).Error; err != nil {
		t.Fatalf("load stock: %v", err)
	}
	if stock != 1 {
		t.Fatalf("restocked quantity = %d, want 1", stock)
	}

	// The same unit cannot be returned twice.
	err = NewRepository(db).CreateReturn(&Return{BusinessID: businessID, SaleID: sale.ID, RefundMethod: RefundCash, Restock: true},
		[]ReturnLineInput{{SaleLineItemID: items[0].ID, Quantity: 1}},
		inventory.NewRepository(db), customers.NewService(customers.NewRepository(db)))
	if !errors.Is(err, ErrOverReturn) {
		t.Fatalf("second return err = %v, want ErrOverReturn", err)
	}
}

func TestRepositoryCreateReturnCreditNote(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	sale, items, _, customerID := seedReturnSale(t, db, businessID, 0)
	customerSvc := customers.NewService(customers.NewRepository(db))

	// Customer balance is 500; a 1000 credit note must be rejected.
	err := NewRepository(db).CreateReturn(&Return{BusinessID: businessID, SaleID: sale.ID, RefundMethod: RefundCreditNote},
		[]ReturnLineInput{{SaleLineItemID: items[0].ID, Quantity: 1}},
		inventory.NewRepository(db), customerSvc)
	if !errors.Is(err, customers.ErrCreditExceedsBalance) {
		t.Fatalf("err = %v, want ErrCreditExceedsBalance", err)
	}

	// Top up the balance and try again: it should settle to zero.
	if err := db.Model(&customers.Customer{}).Where("id = ?", customerID).Update("balance", 1500).Error; err != nil {
		t.Fatalf("top up balance: %v", err)
	}
	ret := &Return{BusinessID: businessID, SaleID: sale.ID, RefundMethod: RefundCreditNote, Restock: false}
	if err := NewRepository(db).CreateReturn(ret, []ReturnLineInput{{SaleLineItemID: items[0].ID, Quantity: 1}},
		inventory.NewRepository(db), customerSvc); err != nil {
		t.Fatalf("credit note return: %v", err)
	}
	var balance int64
	if err := db.Table("customers").Select("balance").Where("id = ?", customerID).Scan(&balance).Error; err != nil {
		t.Fatalf("load balance: %v", err)
	}
	if balance != 500 {
		t.Fatalf("balance = %d, want 500 after 1000 credit note", balance)
	}
}

func TestReturnsNetAnalyticsAndFinance(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	sale, items, _, _ := seedReturnSale(t, db, businessID, 0)

	from := time.Now().Add(-time.Hour)
	to := time.Now().Add(time.Hour)

	before, err := analytics.NewRepository(db).Overview(businessID, from, to, nil)
	if err != nil {
		t.Fatalf("overview before: %v", err)
	}

	ret := &Return{BusinessID: businessID, SaleID: sale.ID, RefundMethod: RefundCash, Restock: true}
	if err := NewRepository(db).CreateReturn(ret, []ReturnLineInput{{SaleLineItemID: items[0].ID, Quantity: 1}},
		inventory.NewRepository(db), customers.NewService(customers.NewRepository(db))); err != nil {
		t.Fatalf("return: %v", err)
	}

	after, err := analytics.NewRepository(db).Overview(businessID, from, to, nil)
	if err != nil {
		t.Fatalf("overview after: %v", err)
	}
	if after.Revenue != before.Revenue-1000 {
		t.Fatalf("net revenue = %d, want %d", after.Revenue, before.Revenue-1000)
	}
	if after.UnitsSold != before.UnitsSold-1 {
		t.Fatalf("net units = %d, want %d", after.UnitsSold, before.UnitsSold-1)
	}

	summary, err := finance.NewRepository(db).Summary(businessID, from, to, nil)
	if err != nil {
		t.Fatalf("finance summary: %v", err)
	}
	if summary.Revenue != after.Revenue {
		t.Fatalf("finance revenue = %d, want %d", summary.Revenue, after.Revenue)
	}
	// Cash refund reduces cash flow on top of the revenue reversal.
	if summary.CashFlow != summary.Revenue {
		t.Fatalf("cash flow = %d, want %d (cash refund reduces it)", summary.CashFlow, summary.Revenue)
	}
}
