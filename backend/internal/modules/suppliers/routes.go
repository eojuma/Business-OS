package suppliers

import (
	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config, publishers ...events.Publisher) {
	handler := NewHandler(NewService(NewRepository(db), publishers...))
	group := rg.Group("/suppliers")
	group.POST("", handler.Create)
	group.GET("", handler.List)
	group.GET("/aging", handler.GetAging)
	group.GET("/:id", handler.Get)
	group.PATCH("/:id", handler.Update)
	group.GET("/:id/scorecard", handler.GetScorecard)
	group.PATCH("/:id/quality", handler.UpdateQuality)
	group.DELETE("/:id", handler.Delete)
	group.POST("/:id/restore", handler.Restore)
	group.POST("/:id/payments", handler.RecordPayment)
	group.GET("/:id/payments", handler.ListPayments)
}
