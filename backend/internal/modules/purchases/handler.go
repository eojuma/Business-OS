package purchases

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ service Service }

func NewHandler(service Service) *Handler { return &Handler{service: service} }

type itemRequest struct {
	ProductID string `json:"product_id" binding:"required,uuid"`
	Quantity  int64  `json:"quantity" binding:"required"`
	UnitCost  int64  `json:"unit_cost"`
	Note      string `json:"note"`
}
type createRequest struct {
	SupplierID string  `json:"supplier_id" binding:"required,uuid"`
	LocationID *string `json:"location_id"`
	AmountPaid int64   `json:"amount_paid"`
	Note       string  `json:"note"`
	// ExpectedAt is a calendar date (YYYY-MM-DD); legacy RFC3339 timestamps are
	// still accepted so existing clients keep working.
	ExpectedAt   *string       `json:"expected_at"`
	TaxInclusive bool          `json:"tax_inclusive"`
	Items        []itemRequest `json:"items" binding:"required,min=1,dive"`
}
type receiveItemRequest struct {
	ItemID         string `json:"item_id"`
	ProductID      string `json:"product_id"`
	ReceivedQty    int64  `json:"received_qty"`
	DiscrepancyQty int64  `json:"discrepancy_qty"`
}
type receiveRequest struct {
	Items []receiveItemRequest `json:"items" binding:"omitempty,dive"`
}

// parseExpectedAt accepts a date-only value (the current wire format) or an
// RFC3339 timestamp (older clients) and returns the date anchored at UTC
// midnight, so the calendar date never shifts between time zones.
func parseExpectedAt(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed, nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return &parsed, nil
	}
	return nil, errors.New("invalid expected_at")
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
	supplierID, _ := uuid.Parse(req.SupplierID)
	expectedAt, err := parseExpectedAt(req.ExpectedAt)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	items := make([]ItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		productID, _ := uuid.Parse(item.ProductID)
		items = append(items, ItemInput{ProductID: productID, Quantity: item.Quantity, UnitCost: item.UnitCost, Note: item.Note})
	}
	var locationID *uuid.UUID
	if req.LocationID != nil && *req.LocationID != "" {
		parsed, err := uuid.Parse(*req.LocationID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return
		}
		locationID = &parsed
	}
	purchase, err := h.service.Create(CreateInput{BusinessID: businessID, SupplierID: supplierID, LocationID: locationID, AmountPaid: req.AmountPaid, Note: req.Note, ExpectedAt: expectedAt, TaxInclusive: req.TaxInclusive, Items: items})
	if errors.Is(err, suppliers.ErrSupplierNotFound) || errors.Is(err, products.ErrProductNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if errors.Is(err, ErrEmptyPurchase) || errors.Is(err, ErrInvalidPurchaseItem) || errors.Is(err, ErrInvalidAmountPaid) {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create purchase")
		return
	}
	response.Success(c, http.StatusCreated, purchase)
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	page := 1
	if raw := c.Query("page"); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 {
			page = p
		}
	}
	limit := 20
	if raw := c.Query("limit"); raw != "" {
		if l, err := strconv.Atoi(raw); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}
	status := c.Query("status")
	supplierID := c.Query("supplier_id")
	var supplierIDPtr *uuid.UUID
	if raw := supplierID; raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid supplier_id")
			return
		}
		supplierIDPtr = &parsed
	}
	var locationIDPtr *uuid.UUID
	if raw := c.Query("location_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return
		}
		locationIDPtr = &parsed
	}
	dateFrom := c.Query("date_from")
	dateTo := c.Query("date_to")
	poNumber := c.Query("po_number")
	var poNumberPtr *string
	if poNumber != "" {
		poNumberPtr = &poNumber
	}
	items, total, err := h.service.ListPaginated(businessID, page, limit, &status, supplierIDPtr, locationIDPtr, &dateFrom, &dateTo, poNumberPtr)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list purchases")
		return
	}
	totalPages := (total + int64(limit) - 1) / int64(limit)
	response.Success(c, http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"page":       page,
			"limit":      limit,
			"total":      total,
			"totalPages": totalPages,
		},
	})
}

func purchaseIDs(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid purchase id")
		return uuid.Nil, uuid.Nil, false
	}
	return businessID, id, true
}
func (h *Handler) Get(c *gin.Context) {
	businessID, id, ok := purchaseIDs(c)
	if !ok {
		return
	}
	item, err := h.service.Get(id, businessID)
	if errors.Is(err, ErrPurchaseNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to fetch purchase")
		return
	}
	response.Success(c, http.StatusOK, item)
}
func (h *Handler) Receive(c *gin.Context) {
	businessID, id, ok := purchaseIDs(c)
	if !ok {
		return
	}
	var req receiveRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	items := make([]ReceiveItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		input := ReceiveItemInput{ReceivedQty: item.ReceivedQty, DiscrepancyQty: item.DiscrepancyQty}
		if item.ItemID != "" {
			itemID, err := uuid.Parse(item.ItemID)
			if err != nil {
				response.Error(c, http.StatusBadRequest, "invalid item_id")
				return
			}
			input.ItemID = &itemID
		}
		if item.ProductID != "" {
			productID, err := uuid.Parse(item.ProductID)
			if err != nil {
				response.Error(c, http.StatusBadRequest, "invalid product_id")
				return
			}
			input.ProductID = productID
		}
		if input.ItemID == nil && input.ProductID == uuid.Nil {
			response.Error(c, http.StatusBadRequest, "each received item needs item_id or product_id")
			return
		}
		items = append(items, input)
	}
	item, err := h.service.Receive(id, businessID, ReceiveInput{Items: items})
	if errors.Is(err, ErrPurchaseNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if errors.Is(err, ErrAlreadyReceived) {
		response.Error(c, http.StatusConflict, err.Error())
		return
	}
	if errors.Is(err, ErrInvalidReceiveQuantity) || errors.Is(err, ErrUnknownReceiveItem) ||
		errors.Is(err, ErrDuplicateReceiveItem) || errors.Is(err, ErrNothingToReceive) {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to receive purchase")
		return
	}
	response.Success(c, http.StatusOK, item)
}

// Update edits a draft purchase. The full editable payload is sent, matching
// the create request shape, and the total is recalculated server-side.
func (h *Handler) Update(c *gin.Context) {
	businessID, id, ok := purchaseIDs(c)
	if !ok {
		return
	}
	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	supplierID, err := uuid.Parse(req.SupplierID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid supplier_id")
		return
	}
	expectedAt, err := parseExpectedAt(req.ExpectedAt)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	items := make([]ItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		productID, err := uuid.Parse(item.ProductID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid product_id")
			return
		}
		items = append(items, ItemInput{ProductID: productID, Quantity: item.Quantity, UnitCost: item.UnitCost, Note: item.Note})
	}
	var locationID *uuid.UUID
	if req.LocationID != nil && *req.LocationID != "" {
		parsed, err := uuid.Parse(*req.LocationID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return
		}
		locationID = &parsed
	}
	purchase, err := h.service.Update(id, businessID, UpdateInput{
		SupplierID:   supplierID,
		LocationID:   locationID,
		AmountPaid:   req.AmountPaid,
		Note:         req.Note,
		ExpectedAt:   expectedAt,
		TaxInclusive: req.TaxInclusive,
		Items:        items,
	})
	switch {
	case errors.Is(err, ErrPurchaseNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrAlreadyReceived), errors.Is(err, ErrPurchasePartiallyReceived):
		response.Error(c, http.StatusConflict, err.Error())
	case errors.Is(err, suppliers.ErrSupplierNotFound), errors.Is(err, products.ErrProductNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrEmptyPurchase), errors.Is(err, ErrInvalidPurchaseItem), errors.Is(err, ErrInvalidAmountPaid):
		response.Error(c, http.StatusBadRequest, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, "failed to update purchase")
	default:
		response.Success(c, http.StatusOK, purchase)
	}
}

// Delete removes a draft purchase and its line items.
func (h *Handler) Delete(c *gin.Context) {
	businessID, id, ok := purchaseIDs(c)
	if !ok {
		return
	}
	err := h.service.Delete(id, businessID)
	switch {
	case errors.Is(err, ErrPurchaseNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrAlreadyReceived), errors.Is(err, ErrPurchasePartiallyReceived):
		response.Error(c, http.StatusConflict, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, "failed to delete purchase")
	default:
		c.Status(http.StatusNoContent)
	}
}
