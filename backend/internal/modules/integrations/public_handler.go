package integrations

import (
	"net/http"
	"time"

	"github.com/businessos/backend/internal/modules/sales"
	sharedmw "github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// PublicHandler serves the documented read-only public API.
type PublicHandler struct {
	repo PublicRepository
	now  func() time.Time
}

// NewPublicHandler builds a public handler backed by repo.
func NewPublicHandler(repo PublicRepository) *PublicHandler {
	return &PublicHandler{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func publicBusinessID(c *gin.Context) (uuid.UUID, bool) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return uuid.Nil, false
	}
	return businessID, true
}

func optionalLocationQuery(c *gin.Context) (*uuid.UUID, bool) {
	raw := c.Query("location_id")
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid location_id")
		return nil, false
	}
	return &id, true
}

// ListProducts returns the business product catalogue.
func (h *PublicHandler) ListProducts(c *gin.Context) {
	businessID, ok := publicBusinessID(c)
	if !ok {
		return
	}
	items, err := h.repo.ListProducts(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list products")
		return
	}
	response.Success(c, http.StatusOK, items)
}

// ListStockLevels returns stock levels, optionally narrowed by location_id.
func (h *PublicHandler) ListStockLevels(c *gin.Context) {
	businessID, ok := publicBusinessID(c)
	if !ok {
		return
	}
	locationID, ok := optionalLocationQuery(c)
	if !ok {
		return
	}
	items, err := h.repo.ListStockLevels(businessID, locationID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list stock levels")
		return
	}
	response.Success(c, http.StatusOK, items)
}

// ListSales returns sales and quotations, optionally filtered by sale_type,
// status or location_id.
func (h *PublicHandler) ListSales(c *gin.Context) {
	businessID, ok := publicBusinessID(c)
	if !ok {
		return
	}
	filter := sales.ListFilter{}
	if raw := c.Query("sale_type"); raw != "" {
		saleType := sales.SaleType(raw)
		if !saleType.Valid() {
			response.Error(c, http.StatusBadRequest, sales.ErrInvalidSaleType.Error())
			return
		}
		filter.SaleType = saleType
	}
	if raw := c.Query("status"); raw != "" {
		status := sales.QuotationStatus(raw)
		switch status {
		case sales.QuotationDraft, sales.QuotationSent, sales.QuotationAccepted, sales.QuotationExpired:
			filter.Status = status
		default:
			response.Error(c, http.StatusBadRequest, sales.ErrInvalidStatusFilter.Error())
			return
		}
	}
	locationID, ok := optionalLocationQuery(c)
	if !ok {
		return
	}
	filter.LocationID = locationID
	items, err := h.repo.ListSales(businessID, filter)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list sales")
		return
	}
	response.Success(c, http.StatusOK, items)
}

// ListCustomers returns the business customer list.
func (h *PublicHandler) ListCustomers(c *gin.Context) {
	businessID, ok := publicBusinessID(c)
	if !ok {
		return
	}
	items, err := h.repo.ListCustomers(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list customers")
		return
	}
	response.Success(c, http.StatusOK, items)
}

// ListSuppliers returns active supplier records.
func (h *PublicHandler) ListSuppliers(c *gin.Context) {
	businessID, ok := publicBusinessID(c)
	if !ok {
		return
	}
	items, err := h.repo.ListSuppliers(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list suppliers")
		return
	}
	response.Success(c, http.StatusOK, items)
}

// AnalyticsOverview returns the revenue, profit and balance summary for a date
// range (YYYY-MM-DD from/to, last 30 days by default).
func (h *PublicHandler) AnalyticsOverview(c *gin.Context) {
	businessID, ok := publicBusinessID(c)
	if !ok {
		return
	}
	to := h.now()
	from := to.AddDate(0, 0, -30)
	if raw := c.Query("from"); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid from date, expected YYYY-MM-DD")
			return
		}
		from = parsed
	}
	if raw := c.Query("to"); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid to date, expected YYYY-MM-DD")
			return
		}
		to = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	if from.After(to) {
		response.Error(c, http.StatusBadRequest, "from date must not be after to date")
		return
	}
	locationID, ok := optionalLocationQuery(c)
	if !ok {
		return
	}
	overview, err := h.repo.AnalyticsOverview(businessID, from, to, locationID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to generate analytics overview")
		return
	}
	response.Success(c, http.StatusOK, overview)
}
