package exports

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type fakeRepository struct {
	currency    string
	currencyErr error
	streamErr   error

	productFilter  ProductFilter
	salesFilter    SalesFilter
	purchaseFilter PurchaseFilter
	customerFilter CustomerFilter
	supplierFilter SupplierFilter
	expenseFilter  ExpenseFilter

	products  []ProductRow
	sales     []SaleRow
	purchases []PurchaseRow
	customers []CustomerRow
	suppliers []SupplierRow
	expenses  []ExpenseRow
}

func (f *fakeRepository) Currency(context.Context, uuid.UUID) (string, error) {
	if f.currencyErr != nil {
		return "", f.currencyErr
	}
	return f.currency, nil
}

func (f *fakeRepository) StreamProducts(_ context.Context, _ uuid.UUID, filter ProductFilter, emit func(ProductRow) error) error {
	f.productFilter = filter
	for _, row := range f.products {
		if err := emit(row); err != nil {
			return err
		}
	}
	return f.streamErr
}

func (f *fakeRepository) StreamSales(_ context.Context, _ uuid.UUID, filter SalesFilter, emit func(SaleRow) error) error {
	f.salesFilter = filter
	for _, row := range f.sales {
		if err := emit(row); err != nil {
			return err
		}
	}
	return f.streamErr
}

func (f *fakeRepository) StreamPurchases(_ context.Context, _ uuid.UUID, filter PurchaseFilter, emit func(PurchaseRow) error) error {
	f.purchaseFilter = filter
	for _, row := range f.purchases {
		if err := emit(row); err != nil {
			return err
		}
	}
	return f.streamErr
}

func (f *fakeRepository) StreamCustomers(_ context.Context, _ uuid.UUID, filter CustomerFilter, emit func(CustomerRow) error) error {
	f.customerFilter = filter
	for _, row := range f.customers {
		if err := emit(row); err != nil {
			return err
		}
	}
	return f.streamErr
}

func (f *fakeRepository) StreamSuppliers(_ context.Context, _ uuid.UUID, filter SupplierFilter, emit func(SupplierRow) error) error {
	f.supplierFilter = filter
	for _, row := range f.suppliers {
		if err := emit(row); err != nil {
			return err
		}
	}
	return f.streamErr
}

func (f *fakeRepository) StreamExpenses(_ context.Context, _ uuid.UUID, filter ExpenseFilter, emit func(ExpenseRow) error) error {
	f.expenseFilter = filter
	for _, row := range f.expenses {
		if err := emit(row); err != nil {
			return err
		}
	}
	return f.streamErr
}

func exportRouter(repo Repository, businessID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.ContextBusinessIDKey, businessID.String())
	})
	handler := NewHandler(repo)
	router.GET("/exports/products", handler.ExportProducts)
	router.GET("/exports/sales", handler.ExportSales)
	router.GET("/exports/purchases", handler.ExportPurchases)
	router.GET("/exports/customers", handler.ExportCustomers)
	router.GET("/exports/suppliers", handler.ExportSuppliers)
	router.GET("/exports/expenses", handler.ExportExpenses)
	return router
}

func readCSV(t *testing.T, body []byte) [][]string {
	t.Helper()
	trimmed := bytes.TrimPrefix(body, []byte("\xEF\xBB\xBF"))
	rows, err := csv.NewReader(bytes.NewReader(trimmed)).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	return rows
}

func TestExportProductsWritesCSV(t *testing.T) {
	businessID := uuid.New()
	repo := &fakeRepository{
		currency: "KES",
		products: []ProductRow{{
			ID:               uuid.New(),
			Name:             "Cement, 50kg",
			Category:         "Building",
			Unit:             "bag",
			Price:            45050,
			CostPrice:        30000,
			SKU:              "CEM-50",
			Barcode:          "123",
			SupplierName:     "Supplier",
			TaxName:          "VAT",
			TaxRateBps:       1600,
			PriceIncludesTax: true,
			CreatedAt:        time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC),
			UpdatedAt:        time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC),
		}},
	}
	router := exportRouter(repo, businessID)

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/exports/products?search=cem", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := response.Header().Get("Content-Disposition"); !strings.HasPrefix(got, `attachment; filename="products-`) || !strings.HasSuffix(got, `.csv"`) {
		t.Fatalf("Content-Disposition = %q", got)
	}
	if repo.productFilter.Search != "cem" {
		t.Fatalf("search = %q", repo.productFilter.Search)
	}

	rows := readCSV(t, response.Body.Bytes())
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if got := strings.Join(rows[0], ","); got != strings.Join([]string{
		"id", "name", "category", "unit", "price", "cost_price", "sku", "barcode",
		"supplier_name", "reorder_point", "reorder_quantity", "tax_name",
		"tax_rate_bps", "price_includes_tax", "created_at", "updated_at", "currency",
	}, ",") {
		t.Fatalf("header = %s", got)
	}
	if rows[1][1] != "Cement, 50kg" || rows[1][4] != "450.50" || rows[1][16] != "KES" {
		t.Fatalf("row = %v", rows[1])
	}
}

func TestExportPurchasesPassesFilters(t *testing.T) {
	businessID := uuid.New()
	supplierID := uuid.New()
	locationID := uuid.New()
	repo := &fakeRepository{currency: "KES"}
	router := exportRouter(repo, businessID)

	query := "/exports/purchases?status=draft&supplier_id=" + supplierID.String() +
		"&location_id=" + locationID.String() +
		"&date_from=2026-01-01&date_to=2026-01-31&po_number=PO-2026-0001"
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, query, nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	if repo.purchaseFilter.Status != "draft" {
		t.Fatalf("status = %q", repo.purchaseFilter.Status)
	}
	if repo.purchaseFilter.SupplierID == nil || *repo.purchaseFilter.SupplierID != supplierID {
		t.Fatalf("supplier = %v", repo.purchaseFilter.SupplierID)
	}
	if repo.purchaseFilter.LocationID == nil || *repo.purchaseFilter.LocationID != locationID {
		t.Fatalf("location = %v", repo.purchaseFilter.LocationID)
	}
	if repo.purchaseFilter.PONumber != "PO-2026-0001" {
		t.Fatalf("po_number = %q", repo.purchaseFilter.PONumber)
	}
	if repo.purchaseFilter.From == nil || repo.purchaseFilter.From.Format(dateOnlyFormat) != "2026-01-01" {
		t.Fatalf("from = %v", repo.purchaseFilter.From)
	}
	if repo.purchaseFilter.To == nil || repo.purchaseFilter.To.Format(time.RFC3339) != "2026-01-31T23:59:59Z" {
		t.Fatalf("to = %v", repo.purchaseFilter.To)
	}
}

func TestExportRejectsInvalidFilters(t *testing.T) {
	router := exportRouter(&fakeRepository{currency: "KES"}, uuid.New())
	for _, path := range []string{
		"/exports/purchases?supplier_id=nope",
		"/exports/purchases?status=unknown",
		"/exports/purchases?date_from=2026-02-30",
		"/exports/purchases?date_from=2026-02-01&date_to=2026-01-01",
		"/exports/sales?status=unknown",
		"/exports/suppliers?include_archived=maybe",
		"/exports/expenses?from=not-a-date",
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		router.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: status %d, want 400", path, response.Code)
		}
	}
}

func TestExportEmptyStreamWritesHeader(t *testing.T) {
	router := exportRouter(&fakeRepository{currency: "KES"}, uuid.New())
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/exports/customers", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	rows := readCSV(t, response.Body.Bytes())
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want header only", len(rows))
	}
}

func TestExportExpensesUsesDefaultRange(t *testing.T) {
	businessID := uuid.New()
	repo := &fakeRepository{currency: "KES"}
	router := exportRouter(repo, businessID)

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/exports/expenses", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	if repo.expenseFilter.From.IsZero() || repo.expenseFilter.To.IsZero() {
		t.Fatalf("default range not set: %+v", repo.expenseFilter)
	}
	if delta := repo.expenseFilter.To.Sub(repo.expenseFilter.From); delta < 29*24*time.Hour || delta > 31*24*time.Hour {
		t.Fatalf("default range = %v", delta)
	}
}

func TestExportRepositoryErrorBeforeRowsReturnsJSON(t *testing.T) {
	repo := &fakeRepository{currency: "KES", streamErr: errors.New("db down")}
	router := exportRouter(repo, uuid.New())
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/exports/products", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", response.Code)
	}
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("Content-Type = %q", response.Header().Get("Content-Type"))
	}
}
