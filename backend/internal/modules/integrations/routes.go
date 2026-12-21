package integrations

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterManagementRoutes mounts API key and webhook administration under the
// authenticated, permission-checked router group.
func RegisterManagementRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config) {
	handler := NewHandler(NewService(NewRepository(db), cfg))

	keys := rg.Group("/api-keys")
	{
		keys.POST("", handler.CreateAPIKey)
		keys.GET("", handler.ListAPIKeys)
		keys.POST("/:id/rotate", handler.RotateAPIKey)
		keys.DELETE("/:id", handler.RevokeAPIKey)
	}

	webhooks := rg.Group("/webhooks")
	{
		webhooks.POST("", handler.CreateWebhook)
		webhooks.GET("", handler.ListWebhooks)
		webhooks.PATCH("/:id", handler.UpdateWebhook)
		webhooks.DELETE("/:id", handler.DeleteWebhook)
		webhooks.POST("/:id/rotate-secret", handler.RotateWebhookSecret)
		webhooks.GET("/:id/deliveries", handler.ListDeliveries)
	}

	rg.POST("/webhook-deliveries/:id/retry", handler.RetryDelivery)
}

// RegisterPublicRoutes mounts the API-key authenticated public API. Each route
// requires the scope named by RequireScope, and the group applies the per-key
// rate limit configured by API_RATE_LIMIT_PER_MINUTE.
func RegisterPublicRoutes(v1 *gin.RouterGroup, db *gorm.DB, cfg *config.Config, services ...Service) {
	var svc Service
	if len(services) > 0 && services[0] != nil {
		svc = services[0]
	} else {
		svc = NewService(NewRepository(db), cfg)
	}
	limit := DefaultRateLimitPerMinute
	if cfg != nil && cfg.APIRateLimitPerMinute > 0 {
		limit = cfg.APIRateLimitPerMinute
	}

	handler := NewPublicHandler(NewPublicRepository(db))
	group := v1.Group("/public")
	group.Use(RequireAPIKey(svc, NewRateLimiter(limit)))
	{
		group.GET("/products", RequireScope(ScopeProductsRead), handler.ListProducts)
		group.GET("/inventory/levels", RequireScope(ScopeInventoryRead), handler.ListStockLevels)
		group.GET("/sales", RequireScope(ScopeSalesRead), handler.ListSales)
		group.GET("/customers", RequireScope(ScopeCustomersRead), handler.ListCustomers)
		group.GET("/suppliers", RequireScope(ScopeSuppliersRead), handler.ListSuppliers)
		group.GET("/analytics/overview", RequireScope(ScopeAnalyticsRead), handler.AnalyticsOverview)
	}
}
