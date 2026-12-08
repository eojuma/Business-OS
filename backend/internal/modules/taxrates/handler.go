package taxrates

import (
	"errors"
	"net/http"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ service Service }

func NewHandler(service Service) *Handler { return &Handler{service: service} }

type createRequest struct {
	Name      string `json:"name" binding:"required"`
	Kind      Kind   `json:"kind"`
	RateBps   int64  `json:"rate_bps"`
	IsDefault bool   `json:"is_default"`
}

type updateRequest struct {
	Name      *string `json:"name"`
	RateBps   *int64  `json:"rate_bps"`
	IsDefault *bool   `json:"is_default"`
	Active    *bool   `json:"active"`
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	rates, err := h.service.List(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list tax rates")
		return
	}
	response.Success(c, http.StatusOK, rates)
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
	rate, err := h.service.Create(CreateInput{
		BusinessID: businessID,
		Name:       req.Name,
		Kind:       req.Kind,
		RateBps:    req.RateBps,
		IsDefault:  req.IsDefault,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidTaxRate) || errors.Is(err, ErrInvalidTaxRateName) || errors.Is(err, ErrInvalidTaxRateKind) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to create tax rate")
		return
	}
	response.Success(c, http.StatusCreated, rate)
}

func (h *Handler) Update(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid tax rate id")
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	rate, err := h.service.Update(id, businessID, UpdateInput{
		Name:      req.Name,
		RateBps:   req.RateBps,
		IsDefault: req.IsDefault,
		Active:    req.Active,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrTaxRateNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrInvalidTaxRate), errors.Is(err, ErrInvalidTaxRateName), errors.Is(err, ErrInvalidTaxRateKind):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to update tax rate")
		}
		return
	}
	response.Success(c, http.StatusOK, rate)
}

func (h *Handler) Delete(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid tax rate id")
		return
	}
	if err := h.service.Delete(id, businessID); err != nil {
		if errors.Is(err, ErrTaxRateNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to disable tax rate")
		return
	}
	response.Success(c, http.StatusOK, gin.H{"deleted": true})
}
