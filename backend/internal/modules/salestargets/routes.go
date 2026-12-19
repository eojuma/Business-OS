package salestargets

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes registers monthly sales-target endpoints. Reads are available
// to analytics viewers; mutations require finance management.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, _ *config.Config) {
	handler := NewHandler(NewService(NewRepository(db)))
	group := rg.Group("/sales-targets")
	{
		group.GET("", handler.List)
		group.POST("", handler.Create)
		group.PUT("/:id", handler.Update)
		group.DELETE("/:id", handler.Delete)
	}
}
