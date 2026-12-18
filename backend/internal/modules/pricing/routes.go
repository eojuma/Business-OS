package pricing

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes registers pricing configuration. Reads are gated by
// finance:read and writes by finance:manage via the route permission map.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, _ *config.Config) {
	handler := NewHandler(NewService(NewRepository(db)))

	rules := rg.Group("/discount-rules")
	{
		rules.GET("", handler.ListRules)
		rules.POST("", handler.CreateRule)
		rules.PATCH("/:id", handler.UpdateRule)
		rules.DELETE("/:id", handler.DeactivateRule)
	}

	promos := rg.Group("/promo-codes")
	{
		promos.GET("", handler.ListPromoCodes)
		promos.POST("", handler.CreatePromoCode)
		promos.PATCH("/:id", handler.UpdatePromoCode)
		promos.DELETE("/:id", handler.DeactivatePromoCode)
	}

	loyalty := rg.Group("/loyalty")
	{
		loyalty.GET("/settings", handler.GetLoyaltySettings)
		loyalty.PATCH("/settings", handler.UpdateLoyaltySettings)
	}
}
