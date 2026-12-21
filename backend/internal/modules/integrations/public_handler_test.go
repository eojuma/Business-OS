package integrations

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/analytics"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/inventory"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/sales"
	"github.com/businessos/backend/internal/modules/suppliers"
	sharedmw "github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type fakePublicRepository struct {
	products      []products.Product
	levels        []inventory.StockLevel
	sales         []sales.Sale
	customers     []customers.Customer
	suppliers     []suppliers.Supplier
	overview      *analytics.Overview
	err           error
	lastBusiness  uuid.UUID
	lastLocation  *uuid.UUID
	lastFilter    sales.ListFilter
	lastFrom      time.Time
	lastTo        time.Time
	overviewCalls int
}

func (f *fakePublicRepository) ListProducts(businessID uuid.UUID) ([]products.Product, error) {
	f.lastBusiness = businessID
	return f.products, f.err
}

func (f *fakePublicRepository) ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]inventory.StockLevel, error) {
	f.lastBusiness = businessID
	f.lastLocation = locationID
	return f.levels, f.err
}

func (f *fakePublicRepository) ListSales(businessID uuid.UUID, filter sales.ListFilter) ([]sales.Sale, error) {
	f.lastBusiness = businessID
	f.lastFilter = filter
	return f.sales, f.err
}

func (f *fakePublicRepository) ListCustomers(businessID uuid.UUID) ([]customers.Customer, error) {
	f.lastBusiness = businessID
	return f.customers, f.err
}

func (f *fakePublicRepository) ListSuppliers(businessID uuid.UUID) ([]suppliers.Supplier, error) {
	f.lastBusiness = businessID
	return f.suppliers, f.err
}

func (f *fakePublicRepository) AnalyticsOverview(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*analytics.Overview, error) {
	f.lastBusiness = businessID
	f.lastFrom = from
	f.lastTo = to
	f.lastLocation = locationID
	f.overviewCalls++
	return f.overview, f.err
}

func newPublicTestRouter(repo PublicRepository, businessID uuid.UUID) (*gin.Engine, *PublicHandler) {
	gin.SetMode(gin.TestMode)
	handler := NewPublicHandler(repo)
	handler.now = func() time.Time { return time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC) }
	router := gin.New()
	group := router.Group("/api/v1/public", func(c *gin.Context) {
		c.Set(sharedmw.ContextBusinessIDKey, businessID.String())
		c.Next()
	})
	group.GET("/products", handler.ListProducts)
	group.GET("/inventory/levels", handler.ListStockLevels)
	group.GET("/sales", handler.ListSales)
	group.GET("/customers", handler.ListCustomers)
	group.GET("/suppliers", handler.ListSuppliers)
	group.GET("/analytics/overview", handler.AnalyticsOverview)
	return router, handler
}

func TestPublicHandlersScopedReads(t *testing.T) {
	businessID := uuid.New()
	locationID := uuid.New()
	repo := &fakePublicRepository{
		products:  []products.Product{{ID: uuid.New(), BusinessID: businessID, Name: "Widget", Unit: "pcs", Price: 1000}},
		levels:    []inventory.StockLevel{{ProductID: uuid.New(), LocationID: locationID, Quantity: 4}},
		sales:     []sales.Sale{{ID: uuid.New(), BusinessID: businessID}},
		customers: []customers.Customer{{ID: uuid.New(), BusinessID: businessID, Name: "Ada"}},
		suppliers: []suppliers.Supplier{{ID: uuid.New(), BusinessID: businessID, Name: "Acme"}},
		overview:  &analytics.Overview{Revenue: 1000},
	}
	router, _ := newPublicTestRouter(repo, businessID)

	for _, path := range []string{
		"/api/v1/public/products",
		"/api/v1/public/inventory/levels",
		"/api/v1/public/sales",
		"/api/v1/public/customers",
		"/api/v1/public/suppliers",
		"/api/v1/public/analytics/overview",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200: %s", path, w.Code, w.Body.String())
		}
		var envelope struct {
			Success bool            `json:"success"`
			Data    json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || !envelope.Success {
			t.Fatalf("GET %s envelope = %s, err=%v", path, w.Body.String(), err)
		}
		if repo.lastBusiness != businessID {
			t.Fatalf("GET %s business = %v, want %v", path, repo.lastBusiness, businessID)
		}
	}

	// Optional filters pass through.
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/inventory/levels?location_id="+locationID.String(), nil))
	if w.Code != http.StatusOK || repo.lastLocation == nil || *repo.lastLocation != locationID {
		t.Fatalf("inventory location filter status=%d location=%v, want %v", w.Code, repo.lastLocation, locationID)
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/sales?sale_type=credit&status=accepted&location_id="+locationID.String(), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("sales filter status = %d, want 200: %s", w.Code, w.Body.String())
	}
	if repo.lastFilter.SaleType != sales.SaleTypeCredit || repo.lastFilter.Status != sales.QuotationAccepted ||
		repo.lastFilter.LocationID == nil || *repo.lastFilter.LocationID != locationID {
		t.Fatalf("sales filter = %+v", repo.lastFilter)
	}
	// Default analytics range is the last 30 days ending now.
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/analytics/overview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("analytics default status = %d, want 200", w.Code)
	}
	if !repo.lastTo.Equal(time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("analytics default to = %v", repo.lastTo)
	}
	if !repo.lastFrom.Equal(repo.lastTo.AddDate(0, 0, -30)) {
		t.Fatalf("analytics default from = %v", repo.lastFrom)
	}
}

func TestPublicHandlersValidation(t *testing.T) {
	repo := &fakePublicRepository{}
	router, _ := newPublicTestRouter(repo, uuid.New())
	for _, path := range []string{
		"/api/v1/public/inventory/levels?location_id=bad",
		"/api/v1/public/sales?sale_type=bad",
		"/api/v1/public/sales?status=bad",
		"/api/v1/public/analytics/overview?from=2026-13-01",
		"/api/v1/public/analytics/overview?to=bad",
		"/api/v1/public/analytics/overview?from=2026-12-10&to=2026-12-01",
		"/api/v1/public/analytics/overview?location_id=bad",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		if w.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400: %s", path, w.Code, w.Body.String())
		}
	}
	repo.err = errTestFailure
	for _, path := range []string{
		"/api/v1/public/products",
		"/api/v1/public/inventory/levels",
		"/api/v1/public/sales",
		"/api/v1/public/customers",
		"/api/v1/public/suppliers",
		"/api/v1/public/analytics/overview",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
		if w.Code != http.StatusInternalServerError {
			t.Errorf("GET %s with repo error status = %d, want 500", path, w.Code)
		}
	}
}

var errTestFailure = &testError{"storage unavailable"}

type testError struct{ message string }

func (e *testError) Error() string { return e.message }
