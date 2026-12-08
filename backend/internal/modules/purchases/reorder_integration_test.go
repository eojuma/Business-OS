package purchases

import (
	"encoding/json"
	"testing"

	"github.com/businessos/backend/internal/modules/inventory"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/google/uuid"
)

type reorderNotifCall struct {
	businessID  uuid.UUID
	purchaseID  uuid.UUID
	poNumber    string
	itemCount   int
	totalAmount int64
}

type fakeReorderNotifier struct{ calls []reorderNotifCall }

func (f *fakeReorderNotifier) NotifyReorderDraft(businessID, purchaseID uuid.UUID, poNumber string, itemCount int, totalAmount int64) error {
	f.calls = append(f.calls, reorderNotifCall{businessID, purchaseID, poNumber, itemCount, totalAmount})
	return nil
}

func i64Ptr(v int64) *int64 { return &v }

func TestReorderGeneratorGroupsAndDeduplicates(t *testing.T) {
	db, businessID := setupTestDB(t)

	supA := suppliers.Supplier{BusinessID: businessID, Name: "Supplier A"}
	supB := suppliers.Supplier{BusinessID: businessID, Name: "Supplier B"}
	for _, s := range []*suppliers.Supplier{&supA, &supB} {
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("seed supplier: %v", err)
		}
	}

	newProduct := func(name string, supplierID uuid.UUID, reorderPoint, reorderQty *int64) uuid.UUID {
		p := &products.Product{
			BusinessID:      businessID,
			Name:            name,
			Unit:            "unit",
			Price:           20000,
			CostPrice:       8000,
			SupplierID:      &supplierID,
			ReorderPoint:    reorderPoint,
			ReorderQuantity: reorderQty,
		}
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed product %s: %v", name, err)
		}
		return p.ID
	}

	// p1/p2 belong to A (defaults + overrides), p3 to B.
	p1 := newProduct("Cement", supA.ID, nil, nil)
	p2 := newProduct("Nails", supA.ID, i64Ptr(50), i64Ptr(20))
	p3 := newProduct("Paint", supB.ID, nil, nil)

	locationID := testLocationID(t, db, businessID)
	levels := []inventory.StockLevel{
		{BusinessID: businessID, LocationID: locationID, ProductID: p1, Quantity: 10, LowStockThreshold: 200},
		{BusinessID: businessID, LocationID: locationID, ProductID: p2, Quantity: 5, LowStockThreshold: 100},
		{BusinessID: businessID, LocationID: locationID, ProductID: p3, Quantity: 0, LowStockThreshold: 30},
	}
	for i := range levels {
		if err := db.Create(&levels[i]).Error; err != nil {
			t.Fatalf("seed stock level: %v", err)
		}
	}

	notifier := &fakeReorderNotifier{}
	created, err := NewReorderGenerator(db, notifier).Run()
	if err != nil {
		t.Fatalf("run reorder: %v", err)
	}
	if created != 2 {
		t.Fatalf("created = %d, want 2 (one PO per supplier)", created)
	}
	if len(notifier.calls) != 2 {
		t.Fatalf("notifications = %d, want 2", len(notifier.calls))
	}

	var pos []Purchase
	if err := db.Preload("Items").Where("business_id = ? AND source = ?", businessID, "reorder").Find(&pos).Error; err != nil {
		t.Fatalf("load POs: %v", err)
	}
	if len(pos) != 2 {
		t.Fatalf("draft POs = %d, want 2", len(pos))
	}

	bySupplier := map[uuid.UUID]Purchase{}
	for _, po := range pos {
		bySupplier[po.SupplierID] = po
		if po.Status != "draft" {
			t.Fatalf("status = %q, want draft", po.Status)
		}
		if len(po.ReorderSnapshot) == 0 {
			t.Fatal("expected a reorder snapshot on the draft")
		}
		var snap []reorderSnapshotLine
		if err := json.Unmarshal(po.ReorderSnapshot, &snap); err != nil {
			t.Fatalf("decode snapshot: %v", err)
		}
		if len(snap) != len(po.Items) {
			t.Fatalf("snapshot lines = %d, items = %d", len(snap), len(po.Items))
		}
	}

	aPO := bySupplier[supA.ID]
	if len(aPO.Items) != 2 {
		t.Fatalf("supplier A items = %d, want 2 (grouped)", len(aPO.Items))
	}
	quantities := map[uuid.UUID]int64{}
	for _, item := range aPO.Items {
		quantities[item.ProductID] = item.Quantity
	}
	if quantities[p1] != 200 {
		t.Fatalf("p1 reorder qty = %d, want default threshold 200", quantities[p1])
	}
	if quantities[p2] != 20 {
		t.Fatalf("p2 reorder qty = %d, want explicit 20", quantities[p2])
	}
	bPO := bySupplier[supB.ID]
	if len(bPO.Items) != 1 || bPO.Items[0].Quantity != 30 {
		t.Fatalf("supplier B items = %+v, want one line of 30", bPO.Items)
	}

	// A second sweep must not create duplicates while drafts are open.
	createdAgain, err := NewReorderGenerator(db, notifier).Run()
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if createdAgain != 0 {
		t.Fatalf("second run created = %d, want 0 (deduplicated)", createdAgain)
	}
}

func TestReorderGeneratorSkipsSupplierWithOpenDraft(t *testing.T) {
	db, businessID := setupTestDB(t)

	supA := suppliers.Supplier{BusinessID: businessID, Name: "Supplier A"}
	supB := suppliers.Supplier{BusinessID: businessID, Name: "Supplier B"}
	for _, s := range []*suppliers.Supplier{&supA, &supB} {
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("seed supplier: %v", err)
		}
	}

	pA := &products.Product{BusinessID: businessID, Name: "Cement", Unit: "unit", Price: 2, CostPrice: 1, SupplierID: &supA.ID}
	pB := &products.Product{BusinessID: businessID, Name: "Paint", Unit: "unit", Price: 2, CostPrice: 1, SupplierID: &supB.ID}
	for _, p := range []*products.Product{pA, pB} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed product: %v", err)
		}
	}
	locationID := testLocationID(t, db, businessID)
	for _, pid := range []uuid.UUID{pA.ID, pB.ID} {
		if err := db.Create(&inventory.StockLevel{BusinessID: businessID, LocationID: locationID, ProductID: pid, Quantity: 0, LowStockThreshold: 10}).Error; err != nil {
			t.Fatalf("seed stock level: %v", err)
		}
	}

	// A manual draft already exists for supplier A.
	if err := NewRepository(db).Create(&Purchase{
		BusinessID: businessID, SupplierID: supA.ID, Status: "draft", TotalAmount: 1,
	}, []PurchaseLineItem{{ProductID: pA.ID, Quantity: 1, UnitCost: 1, Subtotal: 1}}); err != nil {
		t.Fatalf("seed manual draft: %v", err)
	}

	created, err := NewReorderGenerator(db, &fakeReorderNotifier{}).Run()
	if err != nil {
		t.Fatalf("run reorder: %v", err)
	}
	if created != 1 {
		t.Fatalf("created = %d, want 1 (supplier A skipped, B drafted)", created)
	}

	var po Purchase
	if err := db.Where("business_id = ? AND supplier_id = ? AND source = ?", businessID, supB.ID, "reorder").First(&po).Error; err != nil {
		t.Fatalf("expected a reorder draft for supplier B: %v", err)
	}
}
