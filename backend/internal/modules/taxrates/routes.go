package taxrates

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes registers tax-rate configuration. Reads are gated by
// finance:read and writes by finance:manage via the route permission map.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, _ *config.Config) {
	handler := NewHandler(NewService(NewRepository(db)))
	group := rg.Group("/tax-rates")
	{
		group.GET("", handler.List)
		group.POST("", handler.Create)
		group.PATCH("/:id", handler.Update)
		group.DELETE("/:id", handler.Delete)
	}
}
