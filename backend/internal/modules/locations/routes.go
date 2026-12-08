package locations

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, _ *config.Config) {
	handler := NewHandler(NewService(NewRepository(db)))
	group := rg.Group("/locations")
	{
		group.GET("", handler.List)
		group.GET("/default", handler.Default)
		group.POST("", handler.Create)
		group.PATCH("/:id", handler.Update)
		group.DELETE("/:id", handler.Delete)
	}
}
