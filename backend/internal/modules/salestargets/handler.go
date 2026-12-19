package salestargets

import (
	"errors"
	"net/http"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler serves monthly sales-target endpoints.
type Handler struct{ service Service }

// NewHandler creates a handler for the sales-target service.
func NewHandler(service Service) *Handler { return &Handler{service: service} }

type createRequest struct {
	Month                 string     `json:"month"`
	Scope                 string     `json:"scope"`
	ProductID             *uuid.UUID `json:"product_id"`
	Category              string     `json:"category"`
	TargetAmount          int64      `json:"target_amount"`
	AlertThresholdPercent *int       `json:"alert_threshold_percent"`
}

type updateRequest struct {
	TargetAmount          *int64 `json:"target_amount"`
	AlertThresholdPercent *int   `json:"alert_threshold_percent"`
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	items, err := h.service.List(businessID, c.Query("month"))
	if err != nil {
		writeServiceError(c, err, "failed to list sales targets")
		return
	}
	response.Success(c, http.StatusOK, items)
}

func (h *Handler) Create(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	item, err := h.service.Create(CreateInput{
		BusinessID:            businessID,
		Month:                 req.Month,
		Scope:                 req.Scope,
		ProductID:             req.ProductID,
		Category:              req.Category,
		TargetAmount:          req.TargetAmount,
		AlertThresholdPercent: req.AlertThresholdPercent,
	})
	if err != nil {
		writeServiceError(c, err, "failed to create sales target")
		return
	}
	response.Success(c, http.StatusCreated, item)
}

func (h *Handler) Update(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid sales target id")
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.TargetAmount == nil && req.AlertThresholdPercent == nil {
		response.Error(c, http.StatusBadRequest, "provide target_amount or alert_threshold_percent")
		return
	}
	item, err := h.service.Update(id, businessID, UpdateInput{
		TargetAmount:          req.TargetAmount,
		AlertThresholdPercent: req.AlertThresholdPercent,
	})
	if err != nil {
		writeServiceError(c, err, "failed to update sales target")
		return
	}
	response.Success(c, http.StatusOK, item)
}

func (h *Handler) Delete(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid sales target id")
		return
	}
	if err := h.service.Delete(id, businessID); err != nil {
		writeServiceError(c, err, "failed to delete sales target")
		return
	}
	response.Success(c, http.StatusOK, gin.H{"deleted": true})
}

func writeServiceError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, ErrInvalidMonth),
		errors.Is(err, ErrInvalidScope),
		errors.Is(err, ErrInvalidTarget),
		errors.Is(err, ErrInvalidTargetAmount),
		errors.Is(err, ErrInvalidThreshold),
		errors.Is(err, ErrInvalidProduct),
		errors.Is(err, ErrInvalidCategory):
		response.Error(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrTargetNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrDuplicateTarget):
		response.Error(c, http.StatusConflict, err.Error())
	default:
		response.Error(c, http.StatusInternalServerError, fallback)
	}
}
