package products

import (
	"errors"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// supplierValidator checks a preferred supplier belongs to the business by
// reusing the suppliers repository, keeping products decoupled from it.
type supplierValidator struct {
	repo suppliers.Repository
}

func (a *supplierValidator) SupplierExists(businessID, supplierID uuid.UUID) (bool, error) {
	_, err := a.repo.FindByID(supplierID, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config) {
	repo := NewRepository(db)
	svc := NewService(repo, &supplierValidator{repo: suppliers.NewRepository(db)})
	handler := NewHandler(svc)

	group := rg.Group("/products")
	{
		group.POST("", handler.Create)
		group.GET("", handler.List)
		group.GET("/lookup", handler.LookupByBarcode)
		group.GET("/:id", handler.Get)
		group.PATCH("/:id", handler.Update)
		group.DELETE("/:id", handler.Delete)
	}
}
