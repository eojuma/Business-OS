package router

import (
	"context"
	"net/http"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/modules/analytics"
	"github.com/businessos/backend/internal/modules/assistant"
	"github.com/businessos/backend/internal/modules/audit"
	"github.com/businessos/backend/internal/modules/auth"
	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/customers"
	"github.com/businessos/backend/internal/modules/deliveries"
	"github.com/businessos/backend/internal/modules/exports"
	"github.com/businessos/backend/internal/modules/finance"
	"github.com/businessos/backend/internal/modules/integrations"
	"github.com/businessos/backend/internal/modules/inventory"
	"github.com/businessos/backend/internal/modules/invoices"
	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/modules/notifications"
	"github.com/businessos/backend/internal/modules/payments"
	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/purchases"
	"github.com/businessos/backend/internal/modules/receipts"
	"github.com/businessos/backend/internal/modules/reports"
	"github.com/businessos/backend/internal/modules/sales"
	"github.com/businessos/backend/internal/modules/salestargets"
	"github.com/businessos/backend/internal/modules/search"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/businessos/backend/internal/modules/taxrates"
	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// New builds the API router and returns the auth background drain hook.
func New(db *gorm.DB, cfg *config.Config) (*gin.Engine, func(context.Context)) {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	if len(cfg.TrustedProxies) == 0 {
		_ = r.SetTrustedProxies(nil)
	} else if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		_ = r.SetTrustedProxies(nil)
	}
	r.Use(gin.Recovery())
	r.Use(middleware.RequestLogger())
	r.Use(middleware.CORS(cfg))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	v1 := r.Group("/api/v1")
	publisher := integrations.NewPublisher(db)

	waitAuthBackground := auth.RegisterRoutes(v1, db, cfg)
	business.RegisterRoutes(v1, db, cfg)

	protected := v1.Group("")
	protected.Use(middleware.RequireAuth(cfg, middleware.RoleFromDB(db)), middleware.RequireRoutePermission(), audit.Middleware(db))
	{
		locations.RegisterRoutes(protected, db, cfg)
		inventory.RegisterRoutes(protected, db, cfg, publisher)
		products.RegisterRoutes(protected, db, cfg)
		customers.RegisterRoutes(protected, db, cfg, publisher)
		exports.RegisterRoutes(protected, db, cfg)
		suppliers.RegisterRoutes(protected, db, cfg, publisher)
		taxrates.RegisterRoutes(protected, db, cfg)
		pricing.RegisterRoutes(protected, db, cfg)
		sales.RegisterRoutes(protected, db, cfg, publisher)
		salestargets.RegisterRoutes(protected, db, cfg)
		purchases.RegisterRoutes(protected, db, cfg, publisher)
		deliveries.RegisterRoutes(protected, db, cfg)
		finance.RegisterRoutes(protected, db, cfg)
		reports.RegisterRoutes(protected, db, cfg)
		notifications.RegisterRoutes(protected, db, cfg)
		analytics.RegisterRoutes(protected, db, cfg)
		assistant.RegisterRoutes(protected, db, cfg, publisher)
		receipts.RegisterRoutes(protected, db, cfg, publisher)
		invoices.RegisterRoutes(protected, db, cfg, publisher)
		audit.RegisterRoutes(protected, db, cfg)
		search.RegisterRoutes(protected, db, cfg)
		payments.RegisterRoutes(v1, protected, db, cfg, publisher)
		integrations.RegisterManagementRoutes(protected, db, cfg)
	}
	integrations.RegisterPublicRoutes(v1, db, cfg)

	return r, waitAuthBackground
}
