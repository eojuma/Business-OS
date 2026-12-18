package sales

import (
	"errors"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/invoices"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func seedQuotation(t *testing.T, db *gorm.DB, businessID uuid.UUID, validUntil time.Time) (*Sale, uuid.UUID, uuid.UUID) {
	t.Helper()
	product := &products.Product{BusinessID: businessID, Name: "Quote Product", Unit: "unit", Price: 1000}
	customer := &customers.Customer{BusinessID: businessID, Name: "Quote Customer", CreditLimit: 1_000_000}
	if err := db.Create(product).Error; err != nil {
		t.Fatalf("seed product: %v", err)
	}
	if err := db.Create(customer).Error; err != nil {
		t.Fatalf("seed customer: %v", err)
	}

	status := QuotationDraft
	quotation := &Sale{
		BusinessID:  businessID,
		CustomerID:  &customer.ID,
		SaleType:    SaleTypeQuotation,
		Status:      &status,
		ValidUntil:  &validUntil,
		Discount:    100,
		TotalAmount: 1900,
	}
	lines := []SaleLineItem{
		{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, UnitCost: 400, Subtotal: 1000},
		{ProductID: product.ID, Quantity: 1, UnitPrice: 1000, UnitCost: 400, Subtotal: 1000},
	}
	if err := NewRepository(db).CreateSale(quotation, lines, noopInventory{}, noopCustomerCharger{}, nil); err != nil {
		t.Fatalf("create quotation: %v", err)
	}
	return quotation, product.ID, customer.ID
}

func TestRepositoryConvertQuotationPreservesPricingAndPreventsDouble(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	quotation, _, _ := seedQuotation(t, db, businessID, time.Now().AddDate(0, 0, 7))
	repo := NewRepository(db)

	child, err := repo.ConvertQuotation(quotation.ID, businessID, SaleTypeCredit, nil, false, noopInventory{}, noopCustomerCharger{}, nil)
	if err != nil {
		t.Fatalf("convert quotation: %v", err)
	}
	if child.Invoice == nil {
		t.Fatal("expected an invoice on the converted sale")
	}
	if child.SaleType != SaleTypeCredit {
		t.Fatalf("child sale_type = %q, want credit", child.SaleType)
	}
	if child.SourceQuotationID == nil || *child.SourceQuotationID != quotation.ID {
		t.Fatalf("child source_quotation_id = %v, want %s", child.SourceQuotationID, quotation.ID)
	}
	if child.TotalAmount != quotation.TotalAmount || child.Discount != quotation.Discount {
		t.Fatalf("child totals = %d/%d, want %d/%d", child.TotalAmount, child.Discount, quotation.TotalAmount, quotation.Discount)
	}
	if len(child.LineItems) != 2 {
		t.Fatalf("child line items = %d, want 2", len(child.LineItems))
	}
	for _, line := range child.LineItems {
		if line.UnitPrice != 1000 {
			t.Fatalf("line unit_price = %d, want preserved 1000", line.UnitPrice)
		}
	}

	loaded, err := repo.FindByID(quotation.ID, businessID)
	if err != nil {
		t.Fatalf("reload quotation: %v", err)
	}
	if loaded.Status == nil || *loaded.Status != QuotationAccepted {
		t.Fatalf("quotation status = %v, want accepted", loaded.Status)
	}
	if loaded.ConvertedSaleID == nil || *loaded.ConvertedSaleID != child.ID {
		t.Fatalf("quotation converted_sale_id = %v, want %s", loaded.ConvertedSaleID, child.ID)
	}

	if _, err := repo.ConvertQuotation(quotation.ID, businessID, SaleTypeCredit, nil, false, noopInventory{}, noopCustomerCharger{}, nil); !errors.Is(err, ErrAlreadyConverted) {
		t.Fatalf("second convert err = %v, want ErrAlreadyConverted", err)
	}
}

func TestRepositoryConvertQuotationCashInvoiceIsPaid(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	quotation, _, _ := seedQuotation(t, db, businessID, time.Now().AddDate(0, 0, 7))

	child, err := NewRepository(db).ConvertQuotation(quotation.ID, businessID, SaleTypeCash, nil, false, noopInventory{}, noopCustomerCharger{}, nil)
	if err != nil {
		t.Fatalf("convert to cash: %v", err)
	}
	if child.Invoice == nil || child.Invoice.Status != invoices.StatusPaid {
		t.Fatalf("cash invoice = %+v, want paid", child.Invoice)
	}
}

func TestRepositoryConvertExpiredQuotationRejected(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	quotation, _, _ := seedQuotation(t, db, businessID, time.Now().Add(-time.Hour))

	_, err := NewRepository(db).ConvertQuotation(quotation.ID, businessID, SaleTypeCredit, nil, false, noopInventory{}, noopCustomerCharger{}, nil)
	if !errors.Is(err, ErrQuotationExpired) {
		t.Fatalf("err = %v, want ErrQuotationExpired", err)
	}
}

func TestRepositoryQuotationStatusTransitions(t *testing.T) {
	db, businessID := setupSalesInvoiceTestDB(t)
	quotation, _, _ := seedQuotation(t, db, businessID, time.Now().AddDate(0, 0, 7))
	repo := NewRepository(db)

	updated, err := repo.UpdateQuotationStatus(quotation.ID, businessID, QuotationSent)
	if err != nil {
		t.Fatalf("draft->sent: %v", err)
	}
	if updated.Status == nil || *updated.Status != QuotationSent {
		t.Fatalf("status = %v, want sent", updated.Status)
	}

	if _, err := repo.UpdateQuotationStatus(quotation.ID, businessID, QuotationAccepted); err != nil {
		t.Fatalf("sent->accepted: %v", err)
	}

	if _, err := repo.UpdateQuotationStatus(quotation.ID, businessID, QuotationSent); !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf("accepted->sent err = %v, want ErrInvalidStatusTransition", err)
	}
}
