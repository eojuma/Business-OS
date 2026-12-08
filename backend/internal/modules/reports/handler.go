package reports

import (
	"errors"
	"net/http"
	"time"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const dateFormat = "2006-01-02" // Go's reference date, means YYYY-MM-DD

type Handler struct {
	service Service
}

// NewHandler creates a new reports handler with the given service.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// DailySales handles GET /reports/daily-sales.
// Query params: from (YYYY-MM-DD), to (YYYY-MM-DD).
// Returns daily sales summaries for the business.
func (h *Handler) DailySales(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	input := DailySalesReportInput{BusinessID: businessID}
	if raw := c.Query("location_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return
		}
		input.LocationID = &id
	}

	if fromStr := c.Query("from"); fromStr != "" {
		from, err := time.Parse(dateFormat, fromStr)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid 'from' date, expected YYYY-MM-DD")
			return
		}
		input.From = &from
	}

	if toStr := c.Query("to"); toStr != "" {
		to, err := time.Parse(dateFormat, toStr)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid 'to' date, expected YYYY-MM-DD")
			return
		}
		input.To = &to
	}

	summaries, err := h.service.DailySalesReport(input)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to generate report")
		return
	}

	response.Success(c, http.StatusOK, summaries)
}

// TaxSummary handles GET /reports/tax-summary with from/to (YYYY-MM-DD).
func (h *Handler) TaxSummary(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	input := TaxSummaryReportInput{BusinessID: businessID}
	if raw := c.Query("location_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return
		}
		input.LocationID = &id
	}
	if fromStr := c.Query("from"); fromStr != "" {
		from, err := time.Parse(dateFormat, fromStr)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid 'from' date, expected YYYY-MM-DD")
			return
		}
		input.From = &from
	}
	if toStr := c.Query("to"); toStr != "" {
		to, err := time.Parse(dateFormat, toStr)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid 'to' date, expected YYYY-MM-DD")
			return
		}
		input.To = &to
	}
	summary, err := h.service.TaxSummaryReport(input)
	if err != nil {
		if errors.Is(err, ErrInvalidDateRange) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to generate tax summary")
		return
	}
	response.Success(c, http.StatusOK, summary)
}
