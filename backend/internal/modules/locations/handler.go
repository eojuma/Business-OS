package locations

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
	Code      string `json:"code"`
	Address   string `json:"address"`
	IsDefault bool   `json:"is_default"`
}
type updateRequest struct {
	Name      *string `json:"name"`
	Code      *string `json:"code"`
	Address   *string `json:"address"`
	Active    *bool   `json:"active"`
	IsDefault *bool   `json:"is_default"`
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	includeInactive := c.Query("include_inactive") == "true"
	locations, err := h.service.List(businessID, includeInactive)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list locations")
		return
	}
	response.Success(c, http.StatusOK, locations)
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
	location, err := h.service.Create(CreateInput{BusinessID: businessID, Name: req.Name, Code: req.Code, Address: req.Address, IsDefault: req.IsDefault})
	if err != nil {
		handleLocationError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, location)
}

func (h *Handler) Update(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid location id")
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	location, err := h.service.Update(id, businessID, UpdateInput{Name: req.Name, Code: req.Code, Address: req.Address, Active: req.Active, IsDefault: req.IsDefault})
	if err != nil {
		handleLocationError(c, err)
		return
	}
	response.Success(c, http.StatusOK, location)
}

func (h *Handler) Delete(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid location id")
		return
	}
	if err := h.service.Delete(id, businessID); err != nil {
		handleLocationError(c, err)
		return
	}
	response.Success(c, http.StatusOK, gin.H{"deleted": true})
}

func (h *Handler) Default(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	location, err := h.service.Default(businessID)
	if err != nil {
		handleLocationError(c, err)
		return
	}
	response.Success(c, http.StatusOK, location)
}

func handleLocationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrLocationNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrInvalidLocation), errors.Is(err, ErrLastLocation), errors.Is(err, ErrDefaultLocation), errors.Is(err, ErrLocationCodeConflict):
		response.Error(c, http.StatusBadRequest, err.Error())
	default:
		response.Error(c, http.StatusInternalServerError, "location request failed")
	}
}
