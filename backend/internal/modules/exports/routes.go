package exports

import (
	"github.com/businessos/backend/internal/config"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes registers the protected CSV export routes.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, cfg *config.Config) {
	handler := NewHandler(NewRepository(db))
	group := rg.Group("/exports")
	{
		group.GET("/products", handler.ExportProducts)
		group.GET("/sales", handler.ExportSales)
		group.GET("/purchases", handler.ExportPurchases)
		group.GET("/customers", handler.ExportCustomers)
		group.GET("/suppliers", handler.ExportSuppliers)
		group.GET("/expenses", handler.ExportExpenses)
	}
}
