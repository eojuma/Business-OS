package inventory

import (
	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/modules/notifications"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config, publishers ...events.Publisher) {
	repo := NewRepository(db)
	svc := NewService(repo, locations.NewRepository(db), notifications.NewGenerator(db, publishers...))
	handler := NewHandler(svc)

	group := rg.Group("/inventory")
	{
		group.GET("/levels", handler.ListStockLevels)
		group.POST("/movements", handler.RecordMovement)
		group.GET("/movements/:productId", handler.ListMovements)
		group.GET("/levels/:productId", handler.GetStockLevel)
		group.GET("/low-stock", handler.ListLowStock)
		group.POST("/transfers", handler.Transfer)
	}
}
