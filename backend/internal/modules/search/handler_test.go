package search

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type fakeService struct {
	results []Result
	err     error
	gotRole string
	gotQ    string
	gotLim  int
}

func (s *fakeService) Search(_ context.Context, _ uuid.UUID, role, query string, limit int) ([]Result, error) {
	s.gotRole = role
	s.gotQ = query
	s.gotLim = limit
	return s.results, s.err
}

func searchRouter(service Service, businessID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.ContextBusinessIDKey, businessID.String())
		c.Set(middleware.ContextRoleKey, "owner")
	})
	router.GET("/search", NewHandler(service).Search)
	return router
}

func TestSearchHandlerReturnsResults(t *testing.T) {
	invoiceID := uuid.New()
	service := &fakeService{results: []Result{{
		Type:      EntitySale,
		ID:        uuid.New(),
		Title:     "INV-2026-0001",
		Subtitle:  "Acme Ltd",
		Reference: "INV-2026-0001",
		InvoiceID: &invoiceID,
	}}}
	router := searchRouter(service, uuid.New())

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=acme&limit=5", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}
	if service.gotRole != "owner" || service.gotQ != "acme" || service.gotLim != 5 {
		t.Fatalf("service args = role %q, q %q, limit %d", service.gotRole, service.gotQ, service.gotLim)
	}

	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Query   string   `json:"query"`
			Results []Result `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Success || body.Data.Query != "acme" || len(body.Data.Results) != 1 {
		t.Fatalf("body = %+v", body)
	}
	if body.Data.Results[0].InvoiceID == nil || *body.Data.Results[0].InvoiceID != invoiceID {
		t.Fatalf("invoice id = %v", body.Data.Results[0].InvoiceID)
	}
}

func TestSearchHandlerReturnsEmptyArray(t *testing.T) {
	router := searchRouter(&fakeService{results: []Result{}}, uuid.New())
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=missing", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if got := response.Body.String(); !strings.Contains(got, `"results":[]`) {
		t.Fatalf("body = %s", got)
	}
}

func TestSearchHandlerValidatesInput(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "missing query", url: "/search"},
		{name: "short query", url: "/search?q=a"},
		{name: "invalid limit", url: "/search?q=acme&limit=nope"},
		{name: "zero limit", url: "/search?q=acme&limit=0"},
		{name: "limit too high", url: "/search?q=acme&limit=21"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := searchRouter(&fakeService{}, uuid.New())
			response := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.url, nil)
			router.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestSearchHandlerMapsRepositoryFailure(t *testing.T) {
	router := searchRouter(&fakeService{err: errors.New("db down")}, uuid.New())
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/search?q=acme", nil)
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
}
