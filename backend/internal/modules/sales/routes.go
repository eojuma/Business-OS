package sales

import (
	"errors"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/inventory"
	"github.com/businessos/backend/internal/modules/notifications"
	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// inventoryAdapter wraps inventory.Repository so it satisfies sales's
// InventoryMover interface, translating inventory's own
// ErrInsufficientStock into sales's version.
type inventoryAdapter struct {
	repo inventory.Repository
}

func (a *inventoryAdapter) RecordMovementTx(tx *gorm.DB, businessID, locationID, productID uuid.UUID, movementType string, quantity int64, note string) error {
	err := a.repo.RecordMovementTx(tx, businessID, locationID, productID, movementType, quantity, note)
	if errors.Is(err, inventory.ErrInsufficientStock) {
		return ErrInsufficientStock
	}
	return err
}

type customerAdapter struct {
	svc customers.Service
}

func (a *customerAdapter) ChargeCreditTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64, override bool) error {
	err := a.svc.ChargeCreditTx(tx, businessID, customerID, amount, override)
	if errors.Is(err, customers.ErrCreditLimitExceeded) {
		return ErrCreditLimitExceeded
	}
	if errors.Is(err, customers.ErrCreditHold) {
		return ErrCreditHold
	}
	return err
}

func (a *customerAdapter) CreditAccountTx(tx *gorm.DB, businessID, customerID uuid.UUID, amount int64) error {
	err := a.svc.CreditAccountTx(tx, businessID, customerID, amount)
	if errors.Is(err, customers.ErrCreditExceedsBalance) {
		return ErrCreditNoteExceedsBalance
	}
	return err
}

// customerResolverAdapter wraps customers.Service so sales can persist
// walk-in customer details without importing the customers package.
type customerResolverAdapter struct {
	svc customers.Service
}

func (a *customerResolverAdapter) ResolveWalkIn(businessID uuid.UUID, name, phone, email string) (uuid.UUID, error) {
	c, err := a.svc.FindOrCreateByPhone(businessID, name, phone, email)
	if err != nil {
		return uuid.Nil, err
	}
	return c.ID, nil
}

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config, publishers ...events.Publisher) {
	repo := NewRepository(db)
	inventoryRepo := inventory.NewRepository(db)
	productsRepo := products.NewRepository(db)
	customersRepo := customers.NewRepository(db)
	customersSvc := customers.NewService(customersRepo, publishers...)

	inventoryMover := &inventoryAdapter{repo: inventoryRepo}
	customerCharger := &customerAdapter{svc: customersSvc}
	customerResolver := &customerResolverAdapter{svc: customersSvc}

	pricingSvc := pricing.NewService(pricing.NewRepository(db))
	svc := NewService(repo, inventoryMover, productsRepo, customerCharger, notifications.NewGenerator(db, publishers...), customerResolver, pricingSvc, publishers...)
	handler := NewHandler(svc)

	group := rg.Group("/sales")
	{
		group.POST("", handler.Create)
		group.POST("/preview", handler.Preview)
		group.GET("", handler.List)
		group.GET("/:id", handler.Get)
		group.POST("/:id/convert", handler.Convert)
		group.PATCH("/:id/status", handler.UpdateStatus)
		group.POST("/:id/returns", handler.CreateReturn)
		group.GET("/:id/returns", handler.ListReturns)
	}

	returnsGroup := rg.Group("/returns")
	{
		returnsGroup.GET("", handler.ListReturns)
		returnsGroup.GET("/:id", handler.GetReturn)
	}
}

func NewInventoryAdapter(repo inventory.Repository) InventoryMover {
	return &inventoryAdapter{repo: repo}
}

func NewCustomerAdapter(svc customers.Service) CustomerCharger {
	return &customerAdapter{svc: svc}
}

func NewCustomerResolver(svc customers.Service) CustomerResolver {
	return &customerResolverAdapter{svc: svc}
}
