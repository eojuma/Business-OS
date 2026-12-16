package search

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes registers the protected global search endpoint.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, _ *config.Config) {
	handler := NewHandler(NewService(NewRepository(db)))
	rg.GET("/search", handler.Search)
}
