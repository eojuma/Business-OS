package invoices

import (
	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes mounts the invoice endpoints.
// Authenticated: GET /invoices, GET /invoices/:id, POST /invoices/:id/payments.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config, publishers ...events.Publisher) {
	handler := NewHandler(NewService(NewRepository(db), publishers...))
	group := rg.Group("/invoices")
	{
		group.GET("", handler.List)
		group.GET("/:id", handler.Get)
		group.POST("/:id/payments", handler.RecordPayment)
	}
}
