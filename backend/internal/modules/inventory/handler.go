package inventory

import (
	"errors"
	"net/http"

	"github.com/businessos/backend/internal/modules/audit"
	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ service Service }

func NewHandler(service Service) *Handler { return &Handler{service: service} }

type recordMovementRequest struct {
	LocationID *string           `json:"location_id"`
	ProductID  string            `json:"product_id" binding:"required,uuid"`
	Type       MovementType      `json:"type" binding:"required"`
	Direction  MovementDirection `json:"direction"`
	Quantity   int64             `json:"quantity" binding:"required,gt=0"`
	Note       string            `json:"note"`
}

func parseOptionalUUID(raw *string) (*uuid.UUID, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(*raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func (h *Handler) RecordMovement(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	var req recordMovementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	productID, err := uuid.Parse(req.ProductID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product_id")
		return
	}
	locationID, err := parseOptionalUUID(req.LocationID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid location_id")
		return
	}
	level, movement, err := h.service.RecordMovement(RecordMovementInput{
		BusinessID: businessID, LocationID: locationID, ProductID: productID,
		Type: req.Type, Direction: req.Direction, Quantity: req.Quantity, Note: req.Note,
	})
	if err != nil {
		if errors.Is(err, ErrInsufficientStock) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, locations.ErrLocationNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to record stock movement")
		return
	}
	audit.SetEntityID(c, movement.ID)
	response.Success(c, http.StatusCreated, level)
}

func (h *Handler) GetStockLevel(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	productID, err := uuid.Parse(c.Param("productId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product id")
		return
	}
	locationID, ok := queryLocationID(c)
	if !ok {
		return
	}
	level, err := h.service.GetStockLevel(productID, businessID, locationID)
	if err != nil {
		if errors.Is(err, ErrProductNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to fetch stock level")
		return
	}
	response.Success(c, http.StatusOK, level)
}

func (h *Handler) ListStockLevels(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	locationID, ok := queryLocationID(c)
	if !ok {
		return
	}
	levels, err := h.service.ListStockLevels(businessID, locationID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list stock levels")
		return
	}
	response.Success(c, http.StatusOK, levels)
}

func (h *Handler) ListLowStock(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	locationID, ok := queryLocationID(c)
	if !ok {
		return
	}
	levels, err := h.service.ListLowStock(businessID, locationID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list low stock products")
		return
	}
	response.Success(c, http.StatusOK, levels)
}

func (h *Handler) ListMovements(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	productID, err := uuid.Parse(c.Param("productId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product id")
		return
	}
	locationID, ok := queryLocationID(c)
	if !ok {
		return
	}
	movements, err := h.service.ListMovements(productID, businessID, locationID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list stock movements")
		return
	}
	response.Success(c, http.StatusOK, movements)
}

type transferItemRequest struct {
	ProductID string `json:"product_id" binding:"required,uuid"`
	Quantity  int64  `json:"quantity" binding:"required,gt=0"`
}
type transferRequest struct {
	FromLocationID string                `json:"from_location_id" binding:"required,uuid"`
	ToLocationID   string                `json:"to_location_id" binding:"required,uuid"`
	Note           string                `json:"note"`
	Items          []transferItemRequest `json:"items" binding:"required,min=1,dive"`
}

func (h *Handler) Transfer(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	from, err := uuid.Parse(req.FromLocationID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid from_location_id")
		return
	}
	to, err := uuid.Parse(req.ToLocationID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid to_location_id")
		return
	}
	items := make([]TransferItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		productID, err := uuid.Parse(item.ProductID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid product_id")
			return
		}
		items = append(items, TransferItemInput{ProductID: productID, Quantity: item.Quantity})
	}
	var createdBy *uuid.UUID
	if raw, ok := c.Get(middleware.ContextUserIDKey); ok {
		rawString, ok := raw.(string)
		if ok {
			id, parseErr := uuid.Parse(rawString)
			if parseErr == nil {
				createdBy = &id
			}
		}
	}
	transfer, err := h.service.Transfer(TransferRequest{BusinessID: businessID, FromLocationID: from, ToLocationID: to, Note: req.Note, CreatedBy: createdBy, Items: items})
	if err != nil {
		switch {
		case errors.Is(err, ErrInsufficientStock), errors.Is(err, ErrInvalidTransfer):
			response.Error(c, http.StatusBadRequest, err.Error())
		case errors.Is(err, locations.ErrLocationNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to transfer stock")
		}
		return
	}
	response.Success(c, http.StatusCreated, transfer)
}

func queryLocationID(c *gin.Context) (*uuid.UUID, bool) {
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
