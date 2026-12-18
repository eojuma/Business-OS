package products

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type testRepository struct {
	products map[uuid.UUID]*Product
}

func newTestRepository() *testRepository {
	return &testRepository{
		products: make(map[uuid.UUID]*Product),
	}
}

func (r *testRepository) Create(p *Product) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	r.products[p.ID] = p
	return nil
}

func (r *testRepository) FindByID(id, businessID uuid.UUID) (*Product, error) {
	p, ok := r.products[id]
	if !ok || p.BusinessID != businessID {
		return nil, gorm.ErrRecordNotFound
	}
	return p, nil
}

func (r *testRepository) List(businessID uuid.UUID) ([]Product, error) {
	var result []Product
	for _, p := range r.products {
		if p.BusinessID == businessID {
			result = append(result, *p)
		}
	}
	return result, nil
}

func (r *testRepository) Update(p *Product) error {
	if _, ok := r.products[p.ID]; !ok {
		return gorm.ErrRecordNotFound
	}
	r.products[p.ID] = p
	return nil
}

func (r *testRepository) Delete(id, businessID uuid.UUID) error {
	p, ok := r.products[id]
	if !ok || p.BusinessID != businessID {
		return gorm.ErrRecordNotFound
	}
	delete(r.products, id)
	return nil
}

func (r *testRepository) GetPricing(businessID, productID uuid.UUID) (Pricing, error) {
	p, ok := r.products[productID]
	if !ok || p.BusinessID != businessID {
		return Pricing{}, gorm.ErrRecordNotFound
	}
	return Pricing{Name: p.Name, Category: p.Category, Price: p.Price, CostPrice: p.CostPrice, TaxRateID: p.TaxRateID, TaxName: p.TaxName, TaxRateBps: p.TaxRateBps, PriceIncludesTax: p.PriceIncludesTax}, nil
}

func (r *testRepository) ValidateTaxRate(uuid.UUID, uuid.UUID) (bool, error) { return true, nil }

func (r *testRepository) FindByBarcode(businessID uuid.UUID, barcode string) (*Product, error) {
	for _, p := range r.products {
		if p.BusinessID == businessID && p.Barcode == barcode {
			return p, nil
		}
	}
	return nil, ErrBarcodeNotFound
}

func (r *testRepository) BarcodeExists(businessID uuid.UUID, barcode string, excludeID uuid.UUID) (bool, error) {
	for _, p := range r.products {
		if p.BusinessID == businessID && p.Barcode == barcode && p.ID != excludeID {
			return true, nil
		}
	}
	return false, nil
}

func (r *testRepository) UpdateCostPriceTx(tx *gorm.DB, businessID, productID uuid.UUID, costPrice int64) error {
	p, ok := r.products[productID]
	if !ok || p.BusinessID != businessID {
		return gorm.ErrRecordNotFound
	}
	p.CostPrice = costPrice
	return nil
}

func TestCreateProduct(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	input := CreateInput{
		BusinessID: businessID,
		Name:       "Test Product",
		Category:   "Test Category",
		Unit:       "pcs",
		Price:      15000,
		SKU:        "TEST-001",
	}

	product, err := svc.Create(input)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	if product.ID == uuid.Nil {
		t.Fatal("expected product ID to be set")
	}
	if product.BusinessID != businessID {
		t.Fatalf("business_id = %v, want %v", product.BusinessID, businessID)
	}
	if product.Name != "Test Product" {
		t.Fatalf("name = %v, want 'Test Product'", product.Name)
	}
	if product.Price != 15000 {
		t.Fatalf("price = %v, want 15000", product.Price)
	}
	if product.CostPrice != 0 {
		t.Fatalf("cost_price = %v, want 0 (default)", product.CostPrice)
	}
	if product.SKU != "TEST-001" {
		t.Fatalf("sku = %v, want 'TEST-001'", product.SKU)
	}
}

func TestCreateProductRejectsNegativePrice(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	_, err := svc.Create(CreateInput{
		BusinessID: uuid.New(),
		Name:       "Test",
		Unit:       "pcs",
		Price:      -100,
	})
	if err != ErrInvalidPrice {
		t.Fatalf("expected ErrInvalidPrice, got %v", err)
	}
}

func TestGetProduct(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	product := &Product{
		ID:         uuid.New(),
		BusinessID: businessID,
		Name:       "Existing Product",
		Price:      25000,
		CostPrice:  15000,
	}
	repo.products[product.ID] = product

	got, err := svc.Get(product.ID, businessID)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.Name != "Existing Product" {
		t.Fatalf("name = %v, want 'Existing Product'", got.Name)
	}
	if got.Price != 25000 {
		t.Fatalf("price = %v, want 25000", got.Price)
	}
	if got.CostPrice != 15000 {
		t.Fatalf("cost_price = %v, want 15000", got.CostPrice)
	}
}

func TestGetProductNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	_, err := svc.Get(uuid.New(), uuid.New())
	if err != ErrProductNotFound {
		t.Fatalf("expected ErrProductNotFound, got %v", err)
	}
}

func TestGetProductWrongBusiness(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	product := &Product{ID: uuid.New(), BusinessID: businessID, Name: "Test"}
	repo.products[product.ID] = product

	_, err := svc.Get(product.ID, uuid.New())
	if err != ErrProductNotFound {
		t.Fatalf("expected ErrProductNotFound for wrong business, got %v", err)
	}
}

func TestListProducts(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	repo.products[uuid.New()] = &Product{BusinessID: businessID, Name: "A"}
	repo.products[uuid.New()] = &Product{BusinessID: businessID, Name: "B"}
	repo.products[uuid.New()] = &Product{BusinessID: uuid.New(), Name: "C"}

	list, err := svc.List(businessID)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
}

func TestUpdateProduct(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	product := &Product{ID: uuid.New(), BusinessID: businessID, Name: "Old", Price: 10000}
	repo.products[product.ID] = product

	newName := "Updated Name"
	newPrice := int64(20000)
	updated, err := svc.Update(product.ID, businessID, UpdateInput{
		Name:  &newName,
		Price: &newPrice,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Name != "Updated Name" {
		t.Fatalf("name = %v, want 'Updated Name'", updated.Name)
	}
	if updated.Price != 20000 {
		t.Fatalf("price = %v, want 20000", updated.Price)
	}
}

func TestUpdateProductNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	_, err := svc.Update(uuid.New(), uuid.New(), UpdateInput{})
	if err != ErrProductNotFound {
		t.Fatalf("expected ErrProductNotFound, got %v", err)
	}
}

func TestUpdateProductRejectsNegativePrice(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	product := &Product{ID: uuid.New(), BusinessID: businessID}
	repo.products[product.ID] = product

	negPrice := int64(-500)
	_, err := svc.Update(product.ID, businessID, UpdateInput{Price: &negPrice})
	if err != ErrInvalidPrice {
		t.Fatalf("expected ErrInvalidPrice, got %v", err)
	}
}

func TestDeleteProduct(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	businessID := uuid.New()
	product := &Product{ID: uuid.New(), BusinessID: businessID}
	repo.products[product.ID] = product

	err := svc.Delete(product.ID, businessID)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, ok := repo.products[product.ID]; ok {
		t.Fatal("product should be deleted")
	}
}

func TestDeleteProductNotFound(t *testing.T) {
	repo := newTestRepository()
	svc := NewService(repo, nil)

	err := svc.Delete(uuid.New(), uuid.New())
	if err != gorm.ErrRecordNotFound {
		t.Fatalf("expected ErrRecordNotFound, got %v", err)
	}
}

type fakeSupplierValidator struct {
	ok     bool
	err    error
	called *uuid.UUID
}

func (f *fakeSupplierValidator) SupplierExists(businessID, supplierID uuid.UUID) (bool, error) {
	if f.called != nil {
		*f.called = supplierID
	}
	return f.ok, f.err
}

func TestCreateProductWithReorderSetup(t *testing.T) {
	repo := newTestRepository()
	validator := &fakeSupplierValidator{ok: true, called: new(uuid.UUID)}
	svc := NewService(repo, validator)

	supplierID := uuid.New()
	reorderPoint := int64(5)
	reorderQuantity := int64(10)

	p, err := svc.Create(CreateInput{
		BusinessID:      uuid.New(),
		Name:            testProductCement,
		Unit:            testUnitBag,
		Price:           1000,
		SupplierID:      &supplierID,
		ReorderPoint:    &reorderPoint,
		ReorderQuantity: &reorderQuantity,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if p.SupplierID == nil || *p.SupplierID != supplierID {
		t.Fatalf("supplier_id = %v, want %s", p.SupplierID, supplierID)
	}
	if p.ReorderPoint == nil || *p.ReorderPoint != reorderPoint {
		t.Fatalf("reorder_point = %v, want %d", p.ReorderPoint, reorderPoint)
	}
	if p.ReorderQuantity == nil || *p.ReorderQuantity != reorderQuantity {
		t.Fatalf("reorder_quantity = %v, want %d", p.ReorderQuantity, reorderQuantity)
	}
	if validator.called == nil || *validator.called != supplierID {
		t.Fatalf("expected supplier validation for %s", supplierID)
	}
}

func TestCreateProductRejectsNegativeReorder(t *testing.T) {
	svc := NewService(newTestRepository(), &fakeSupplierValidator{ok: true})
	negative := int64(-1)
	if _, err := svc.Create(CreateInput{
		BusinessID:   uuid.New(),
		Name:         testProductCement,
		Unit:         testUnitBag,
		Price:        1000,
		ReorderPoint: &negative,
	}); err != ErrInvalidReorderSetup {
		t.Fatalf("err = %v, want ErrInvalidReorderSetup", err)
	}
}

func TestCreateProductRejectsUnknownSupplier(t *testing.T) {
	svc := NewService(newTestRepository(), &fakeSupplierValidator{ok: false})
	supplierID := uuid.New()
	if _, err := svc.Create(CreateInput{
		BusinessID: uuid.New(),
		Name:       testProductCement,
		Unit:       testUnitBag,
		Price:      1000,
		SupplierID: &supplierID,
	}); err != ErrSupplierNotFound {
		t.Fatalf("err = %v, want ErrSupplierNotFound", err)
	}
}

func TestUpdateProductReorderSettings(t *testing.T) {
	repo := newTestRepository()
	businessID := uuid.New()
	svc := NewService(repo, &fakeSupplierValidator{ok: true})

	created, err := svc.Create(CreateInput{BusinessID: businessID, Name: testProductCement, Unit: testUnitBag, Price: 1000})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	supplierID := uuid.New()
	reorderPoint := int64(7)
	updated, err := svc.Update(created.ID, businessID, UpdateInput{
		SupplierID:   &supplierID,
		ReorderPoint: &reorderPoint,
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.SupplierID == nil || *updated.SupplierID != supplierID {
		t.Fatalf("supplier_id = %v, want %s", updated.SupplierID, supplierID)
	}
	if updated.ReorderPoint == nil || *updated.ReorderPoint != reorderPoint {
		t.Fatalf("reorder_point = %v, want %d", updated.ReorderPoint, reorderPoint)
	}
}

func TestCreateRejectsDuplicateBarcode(t *testing.T) {
	repo := newTestRepository()
	service := NewService(repo, nil)
	businessID := uuid.New()
	if _, err := service.Create(CreateInput{BusinessID: businessID, Name: "First", Unit: testUnitPiece, Barcode: "12345"}); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, err := service.Create(CreateInput{BusinessID: businessID, Name: "Second", Unit: testUnitPiece, Barcode: " 12345 "}); err != ErrDuplicateBarcode {
		t.Fatalf("error = %v, want %v", err, ErrDuplicateBarcode)
	}
}

func TestLookupByBarcodeIsTenantScoped(t *testing.T) {
	repo := newTestRepository()
	service := NewService(repo, nil)
	businessID := uuid.New()
	product, err := service.Create(CreateInput{BusinessID: businessID, Name: testProductCement, Unit: testUnitBag, Barcode: "BC-1"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	found, err := service.LookupByBarcode(businessID, " BC-1 ")
	if err != nil || found.ID != product.ID {
		t.Fatalf("lookup = %+v, %v", found, err)
	}
	if _, err := service.LookupByBarcode(uuid.New(), "BC-1"); err != ErrBarcodeNotFound {
		t.Fatalf("cross-tenant error = %v, want %v", err, ErrBarcodeNotFound)
	}
	if _, err := service.LookupByBarcode(businessID, "missing"); err != ErrBarcodeNotFound {
		t.Fatalf("missing error = %v, want %v", err, ErrBarcodeNotFound)
	}
}
