package purchases

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/products"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type testRepository struct {
	created    *Purchase
	receiveErr error
}

func (r *testRepository) Create(p *Purchase, items []PurchaseLineItem) error {
	r.created = p
	p.Items = items
	return nil
}
func (r *testRepository) FindByID(uuid.UUID, uuid.UUID) (*Purchase, error) {
	return nil, gorm.ErrRecordNotFound
}
func (r *testRepository) List(uuid.UUID, *uuid.UUID) ([]Purchase, error) { return nil, nil }
func (r *testRepository) Receive(uuid.UUID, uuid.UUID, []ReceiveItemInput, InventoryReceiver, SupplierCharger, ProductCostUpdater) (*Purchase, error) {
	return nil, r.receiveErr
}
func (r *testRepository) ListPaginated(uuid.UUID, int, int, *string, *uuid.UUID, *uuid.UUID, *string, *string, *string) ([]Purchase, int64, error) {
	return nil, 0, nil
}
func (r *testRepository) Update(uuid.UUID, uuid.UUID, uuid.UUID, *uuid.UUID, int64, string, *time.Time, bool, int64, int64, int64, []PurchaseLineItem) (*Purchase, error) {
	return nil, nil
}
func (r *testRepository) Delete(uuid.UUID, uuid.UUID) error { return nil }
func (r *testRepository) CreateReorderDraft(uuid.UUID, uuid.UUID, []PurchaseLineItem, json.RawMessage, int64, int64, int64) (*Purchase, error) {
	return nil, nil
}
func (r *testRepository) SuppliersWithOpenDraft(uuid.UUID) (map[uuid.UUID]bool, error) {
	return nil, nil
}
func (r *testRepository) GetProductPricing(_, productID uuid.UUID) (products.Pricing, error) {
	return products.Pricing{Name: "test product", Price: 0, CostPrice: 0}, nil
}
func (r *testRepository) DefaultWithholdingRate(uuid.UUID) (int64, error) { return 0, nil }

func TestCreateCalculatesPurchaseTotal(t *testing.T) {
	repo := &testRepository{}
	service := NewService(repo, nil, nil, nil)
	purchase, err := service.Create(CreateInput{
		BusinessID: uuid.New(), SupplierID: uuid.New(), AmountPaid: 500,
		Items: []ItemInput{{ProductID: uuid.New(), Quantity: 3, UnitCost: 200}, {ProductID: uuid.New(), Quantity: 2, UnitCost: 150}},
	})
	if err != nil {
		t.Fatalf("create purchase: %v", err)
	}
	if purchase.TotalAmount != 900 {
		t.Fatalf("total = %d, want 900", purchase.TotalAmount)
	}
	if len(purchase.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(purchase.Items))
	}
}

func TestCreateRejectsOverpayment(t *testing.T) {
	service := NewService(&testRepository{}, nil, nil, nil)
	_, err := service.Create(CreateInput{BusinessID: uuid.New(), SupplierID: uuid.New(), AmountPaid: 201, Items: []ItemInput{{ProductID: uuid.New(), Quantity: 1, UnitCost: 200}}})
	if err != ErrInvalidAmountPaid {
		t.Fatalf("error = %v, want %v", err, ErrInvalidAmountPaid)
	}
}

func TestCreateRejectsOverflowingLineTotal(t *testing.T) {
	service := NewService(&testRepository{}, nil, nil, nil)
	_, err := service.Create(CreateInput{
		BusinessID: uuid.New(),
		SupplierID: uuid.New(),
		Items:      []ItemInput{{ProductID: uuid.New(), Quantity: 2, UnitCost: math.MaxInt64/2 + 1}},
	})
	if err != ErrInvalidPurchaseItem {
		t.Fatalf("error = %v, want %v", err, ErrInvalidPurchaseItem)
	}
}

func TestCreateRejectsOverflowingTotal(t *testing.T) {
	service := NewService(&testRepository{}, nil, nil, nil)
	_, err := service.Create(CreateInput{
		BusinessID: uuid.New(),
		SupplierID: uuid.New(),
		Items: []ItemInput{
			{ProductID: uuid.New(), Quantity: 1, UnitCost: math.MaxInt64 - 10},
			{ProductID: uuid.New(), Quantity: 1, UnitCost: 20},
		},
	})
	if err != ErrInvalidPurchaseItem {
		t.Fatalf("error = %v, want %v", err, ErrInvalidPurchaseItem)
	}
}

func TestCreateStoresExpectedDateAndLineNotes(t *testing.T) {
	repo := &testRepository{}
	service := NewService(repo, nil, nil, nil)

	expectedAt := time.Date(2026, time.November, 5, 0, 0, 0, 0, time.UTC)
	productID := uuid.New()
	purchase, err := service.Create(CreateInput{
		BusinessID: uuid.New(),
		SupplierID: uuid.New(),
		ExpectedAt: &expectedAt,
		Items: []ItemInput{
			{ProductID: productID, Quantity: 2, UnitCost: 150, Note: "deliver to warehouse B"},
		},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if purchase.ExpectedAt == nil || !purchase.ExpectedAt.Equal(expectedAt) {
		t.Fatalf("expected_at = %v, want %v", purchase.ExpectedAt, expectedAt)
	}
	if len(purchase.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(purchase.Items))
	}
	if purchase.Items[0].Note != "deliver to warehouse B" {
		t.Fatalf("item note = %q, want %q", purchase.Items[0].Note, "deliver to warehouse B")
	}
}

func TestFormatPONumber(t *testing.T) {
	tests := []struct {
		year     int
		sequence int64
		want     string
	}{
		{2026, 1, "PO-2026-0001"},
		{2026, 42, "PO-2026-0042"},
		{2026, 9999, "PO-2026-9999"},
		{2026, 10000, "PO-2026-10000"},
	}
	for _, tt := range tests {
		if got := formatPONumber(tt.year, tt.sequence); got != tt.want {
			t.Fatalf("formatPONumber(%d, %d) = %q, want %q", tt.year, tt.sequence, got, tt.want)
		}
	}
}

func TestReceivePlanAllRemaining(t *testing.T) {
	productA, productB := uuid.New(), uuid.New()
	items := []PurchaseLineItem{
		{ProductID: productA, Quantity: 5, ReceivedQty: 2},
		{ProductID: productB, Quantity: 4, ReceivedQty: 4},
	}

	plan, err := receivePlan(items, nil)
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	// productB is fully received, so only productA remains.
	if len(plan) != 1 || plan[0].Received != 3 || plan[0].Discrepancy != 0 {
		t.Fatalf("plan = %v, want {0: received 3}", plan)
	}
}

func TestReceivePlanRequestedQuantities(t *testing.T) {
	productA, productB := uuid.New(), uuid.New()
	items := []PurchaseLineItem{
		{ProductID: productA, Quantity: 5, ReceivedQty: 2},
		{ProductID: productB, Quantity: 4, ReceivedQty: 0},
	}

	plan, err := receivePlan(items, []ReceiveItemInput{
		{ProductID: productA, ReceivedQty: 1},
		{ProductID: productB, ReceivedQty: 4},
	})
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	if plan[0].Received != 1 || plan[1].Received != 4 {
		t.Fatalf("plan = %v, want {0: received 1, 1: received 4}", plan)
	}
}

func TestReceivePlanDistributesAcrossDuplicateProductLines(t *testing.T) {
	product := uuid.New()
	items := []PurchaseLineItem{
		{ProductID: product, Quantity: 2},
		{ProductID: product, Quantity: 3},
	}

	// Four units fill the first line and take two from the second.
	plan, err := receivePlan(items, []ReceiveItemInput{{ProductID: product, ReceivedQty: 4}})
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	if plan[0].Received != 2 || plan[1].Received != 2 {
		t.Fatalf("plan = %v, want {0: received 2, 1: received 2}", plan)
	}

	// Once the first line is complete, quantity comes from the next line.
	items[0].ReceivedQty = 2
	plan, err = receivePlan(items, []ReceiveItemInput{{ProductID: product, ReceivedQty: 2}})
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	if plan[1].Received != 2 {
		t.Fatalf("plan = %v, want {1: received 2}", plan)
	}

	// More than both lines can supply is rejected.
	if _, err := receivePlan(items, []ReceiveItemInput{{ProductID: product, ReceivedQty: 4}}); err != ErrInvalidReceiveQuantity {
		t.Fatalf("error = %v, want %v", err, ErrInvalidReceiveQuantity)
	}
}

func TestReceivePlanReceivesByLineItemID(t *testing.T) {
	product := uuid.New()
	firstID, secondID := uuid.New(), uuid.New()
	items := []PurchaseLineItem{
		{ID: firstID, ProductID: product, Quantity: 2, UnitCost: 100},
		{ID: secondID, ProductID: product, Quantity: 3, UnitCost: 200},
	}

	// Target the second line only: the first line's quantity must not move.
	plan, err := receivePlan(items, []ReceiveItemInput{{ItemID: &secondID, ProductID: product, ReceivedQty: 3}})
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	if len(plan) != 1 || plan[1].Received != 3 {
		t.Fatalf("plan = %v, want {1: received 3}", plan)
	}

	// An unknown line, a duplicate line and an over-receipt are all rejected.
	unknown := uuid.New()
	if _, err := receivePlan(items, []ReceiveItemInput{{ItemID: &unknown, ReceivedQty: 1}}); err != ErrUnknownReceiveItem {
		t.Fatalf("error = %v, want %v", err, ErrUnknownReceiveItem)
	}
	if _, err := receivePlan(items, []ReceiveItemInput{
		{ItemID: &firstID, ReceivedQty: 1},
		{ItemID: &firstID, ReceivedQty: 1},
	}); err != ErrDuplicateReceiveItem {
		t.Fatalf("error = %v, want %v", err, ErrDuplicateReceiveItem)
	}
	if _, err := receivePlan(items, []ReceiveItemInput{{ItemID: &firstID, ReceivedQty: 3}}); err != ErrInvalidReceiveQuantity {
		t.Fatalf("error = %v, want %v", err, ErrInvalidReceiveQuantity)
	}
}

func TestReceivePlanCapsMixedItemAndProductRequests(t *testing.T) {
	product, itemID := uuid.New(), uuid.New()
	items := []PurchaseLineItem{{ID: itemID, ProductID: product, Quantity: 5, UnitCost: 100}}

	// The two shapes draw from the same line budget.
	_, err := receivePlan(items, []ReceiveItemInput{
		{ItemID: &itemID, ReceivedQty: 4},
		{ProductID: product, ReceivedQty: 5},
	})
	if err != ErrInvalidReceiveQuantity {
		t.Fatalf("error = %v, want %v", err, ErrInvalidReceiveQuantity)
	}

	plan, err := receivePlan(items, []ReceiveItemInput{
		{ItemID: &itemID, ReceivedQty: 2},
		{ProductID: product, ReceivedQty: 3},
	})
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	if plan[0].Received != 5 {
		t.Fatalf("plan = %v, want {0: received 5}", plan)
	}
}

func TestReceivePlanRejectsOverReceipt(t *testing.T) {
	productA := uuid.New()
	items := []PurchaseLineItem{{ProductID: productA, Quantity: 5, ReceivedQty: 2}}

	_, err := receivePlan(items, []ReceiveItemInput{{ProductID: productA, ReceivedQty: 4}})
	if err != ErrInvalidReceiveQuantity {
		t.Fatalf("error = %v, want %v", err, ErrInvalidReceiveQuantity)
	}
}

func TestReceivePlanRejectsNonPositiveQuantity(t *testing.T) {
	productA := uuid.New()
	items := []PurchaseLineItem{{ProductID: productA, Quantity: 5}}

	for _, quantity := range []int64{0, -1} {
		_, err := receivePlan(items, []ReceiveItemInput{{ProductID: productA, ReceivedQty: quantity}})
		if err != ErrInvalidReceiveQuantity {
			t.Fatalf("quantity %d: error = %v, want %v", quantity, err, ErrInvalidReceiveQuantity)
		}
	}
	for _, discrepancy := range []int64{-1} {
		_, err := receivePlan(items, []ReceiveItemInput{{ProductID: productA, DiscrepancyQty: discrepancy}})
		if err != ErrInvalidReceiveQuantity {
			t.Fatalf("discrepancy %d: error = %v, want %v", discrepancy, err, ErrInvalidReceiveQuantity)
		}
	}
}

func TestReceivePlanRecordsRejectedQuantities(t *testing.T) {
	product := uuid.New()
	itemID := uuid.New()
	items := []PurchaseLineItem{{ID: itemID, ProductID: product, Quantity: 5}}

	plan, err := receivePlan(items, []ReceiveItemInput{{
		ItemID:         &itemID,
		ProductID:      product,
		ReceivedQty:    2,
		DiscrepancyQty: 3,
	}})
	if err != nil {
		t.Fatalf("receivePlan failed: %v", err)
	}
	if plan[0].Received != 2 || plan[0].Discrepancy != 3 {
		t.Fatalf("plan = %+v, want received 2 and discrepancy 3", plan[0])
	}

	// Received and rejected units share the same remaining quantity.
	if _, err := receivePlan(items, []ReceiveItemInput{{ProductID: product, ReceivedQty: 3, DiscrepancyQty: 3}}); err != ErrInvalidReceiveQuantity {
		t.Fatalf("error = %v, want %v", err, ErrInvalidReceiveQuantity)
	}

	// Discrepancy-only receipts can close a line without adding stock.
	plan, err = receivePlan(items, []ReceiveItemInput{{ProductID: product, DiscrepancyQty: 5}})
	if err != nil {
		t.Fatalf("discrepancy-only receivePlan failed: %v", err)
	}
	if plan[0].Received != 0 || plan[0].Discrepancy != 5 {
		t.Fatalf("plan = %+v, want received 0 and discrepancy 5", plan[0])
	}
}

func TestReceivePlanRejectsUnknownProduct(t *testing.T) {
	items := []PurchaseLineItem{{ProductID: uuid.New(), Quantity: 5}}

	_, err := receivePlan(items, []ReceiveItemInput{{ProductID: uuid.New(), ReceivedQty: 1}})
	if err != ErrUnknownReceiveItem {
		t.Fatalf("error = %v, want %v", err, ErrUnknownReceiveItem)
	}
}

func TestReceivePlanRejectsDuplicateProduct(t *testing.T) {
	productA := uuid.New()
	items := []PurchaseLineItem{{ProductID: productA, Quantity: 5}}

	_, err := receivePlan(items, []ReceiveItemInput{
		{ProductID: productA, ReceivedQty: 1},
		{ProductID: productA, ReceivedQty: 1},
	})
	if err != ErrDuplicateReceiveItem {
		t.Fatalf("error = %v, want %v", err, ErrDuplicateReceiveItem)
	}
}

func TestReceivePlanNothingToReceive(t *testing.T) {
	items := []PurchaseLineItem{{ProductID: uuid.New(), Quantity: 5, ReceivedQty: 5}}

	_, err := receivePlan(items, nil)
	if err != ErrNothingToReceive {
		t.Fatalf("error = %v, want %v", err, ErrNothingToReceive)
	}
}

func TestServiceReceiveMapsNotFound(t *testing.T) {
	service := NewService(&testRepository{receiveErr: gorm.ErrRecordNotFound}, nil, nil, nil)

	_, err := service.Receive(uuid.New(), uuid.New(), ReceiveInput{})
	if err != ErrPurchaseNotFound {
		t.Fatalf("error = %v, want %v", err, ErrPurchaseNotFound)
	}
}
