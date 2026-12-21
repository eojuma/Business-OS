package integrations

import (
	"time"

	"github.com/businessos/backend/internal/modules/analytics"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/inventory"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/sales"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PublicRepository reads business-scoped resources exposed by the public API.
type PublicRepository interface {
	ListProducts(businessID uuid.UUID) ([]products.Product, error)
	ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]inventory.StockLevel, error)
	ListSales(businessID uuid.UUID, filter sales.ListFilter) ([]sales.Sale, error)
	ListCustomers(businessID uuid.UUID) ([]customers.Customer, error)
	ListSuppliers(businessID uuid.UUID) ([]suppliers.Supplier, error)
	AnalyticsOverview(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*analytics.Overview, error)
}

type publicRepository struct {
	products  products.Repository
	inventory inventory.Repository
	sales     sales.Repository
	customers customers.Repository
	suppliers suppliers.Repository
	analytics analytics.Repository
}

// NewPublicRepository builds the read model for the public API.
func NewPublicRepository(db *gorm.DB) PublicRepository {
	return &publicRepository{
		products:  products.NewRepository(db),
		inventory: inventory.NewRepository(db),
		sales:     sales.NewRepository(db),
		customers: customers.NewRepository(db),
		suppliers: suppliers.NewRepository(db),
		analytics: analytics.NewRepository(db),
	}
}

func (r *publicRepository) ListProducts(businessID uuid.UUID) ([]products.Product, error) {
	return r.products.List(businessID)
}

func (r *publicRepository) ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]inventory.StockLevel, error) {
	return r.inventory.ListStockLevels(businessID, locationID)
}

func (r *publicRepository) ListSales(businessID uuid.UUID, filter sales.ListFilter) ([]sales.Sale, error) {
	return r.sales.List(businessID, filter)
}

func (r *publicRepository) ListCustomers(businessID uuid.UUID) ([]customers.Customer, error) {
	return r.customers.List(businessID)
}

func (r *publicRepository) ListSuppliers(businessID uuid.UUID) ([]suppliers.Supplier, error) {
	return r.suppliers.List(businessID, false)
}

func (r *publicRepository) AnalyticsOverview(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*analytics.Overview, error) {
	return r.analytics.Overview(businessID, from, to, locationID)
}
