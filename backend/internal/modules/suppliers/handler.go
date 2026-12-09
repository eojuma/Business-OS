package suppliers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ service Service }

func NewHandler(service Service) *Handler { return &Handler{service: service} }

type createRequest struct {
	Name         string `json:"name" binding:"required"`
	Phone        string `json:"phone"`
	Email        string `json:"email"`
	Address      string `json:"address"`
	PaymentTerms string `json:"payment_terms"`
}
type updateRequest struct {
	Name         *string `json:"name"`
	Phone        *string `json:"phone"`
	Email        *string `json:"email"`
	Address      *string `json:"address"`
	PaymentTerms *string `json:"payment_terms"`
}
type paymentRequest struct {
	Amount int64  `json:"amount" binding:"required"`
	Note   string `json:"note"`
}
type qualityRequest struct {
	Rating *int   `json:"rating"`
	Note   string `json:"note"`
}

func businessAndID(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid supplier id")
		return uuid.Nil, uuid.Nil, false
	}
	return businessID, id, true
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
	supplier, err := h.service.Create(CreateInput{BusinessID: businessID, Name: req.Name, Phone: req.Phone, Email: req.Email, Address: req.Address, PaymentTerms: req.PaymentTerms})
	if errors.Is(err, ErrInvalidPaymentTerms) {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to create supplier")
		return
	}
	response.Success(c, http.StatusCreated, supplier)
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	includeArchived := false
	if raw := c.Query("include_archived"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid include_archived")
			return
		}
		includeArchived = parsed
	}
	search := strings.TrimSpace(c.Query("search"))
	rawPage := c.Query("page")
	rawLimit := c.Query("limit")

	// Preserve the existing unpaginated response for callers that only need
	// the full list (for example, the purchase form's supplier picker).
	if rawPage == "" && rawLimit == "" && search == "" {
		items, err := h.service.List(businessID, includeArchived)
		if err != nil {
			response.Error(c, http.StatusInternalServerError, "failed to list suppliers")
			return
		}
		response.Success(c, http.StatusOK, items)
		return
	}

	page := 1
	if rawPage != "" {
		parsed, err := strconv.Atoi(rawPage)
		if err != nil || parsed < 1 {
			response.Error(c, http.StatusBadRequest, "invalid page")
			return
		}
		page = parsed
	}

	limit := 20
	if rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			response.Error(c, http.StatusBadRequest, "invalid limit")
			return
		}
		if parsed > 100 {
			parsed = 100
		}
		limit = parsed
	}

	items, total, err := h.service.ListPaginated(businessID, page, limit, search, includeArchived)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list suppliers")
		return
	}

	totalPages := int64(0)
	if total > 0 {
		totalPages = (total + int64(limit) - 1) / int64(limit)
	}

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

func (h *Handler) GetAging(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	asOf := time.Now().UTC()
	if raw, provided := c.GetQuery("as_of"); provided {
		asOf, err = time.Parse(time.RFC3339, raw)
		asOf = asOf.UTC()
		if err != nil || asOf.Year() < 1 || asOf.Year() > 9999 {
			response.Error(c, http.StatusBadRequest, "as_of must be an RFC3339 timestamp")
			return
		}
	}
	report, err := h.service.GetAging(c.Request.Context(), businessID, asOf)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to load supplier aging report")
		return
	}
	response.Success(c, http.StatusOK, report)
}

func (h *Handler) Get(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	item, err := h.service.Get(id, businessID)
	if errors.Is(err, ErrSupplierNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to fetch supplier")
		return
	}
	response.Success(c, http.StatusOK, item)
}

func (h *Handler) Update(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	item, err := h.service.Update(id, businessID, UpdateInput{
		Name:         req.Name,
		Phone:        req.Phone,
		Email:        req.Email,
		Address:      req.Address,
		PaymentTerms: req.PaymentTerms,
	})
	if errors.Is(err, ErrSupplierNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if errors.Is(err, ErrInvalidPaymentTerms) {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to update supplier")
		return
	}
	response.Success(c, http.StatusOK, item)
}

func (h *Handler) Delete(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	err := h.service.Delete(id, businessID)
	if errors.Is(err, ErrSupplierNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if errors.Is(err, ErrSupplierHasPurchases) {
		response.Error(c, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to delete supplier")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Restore(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	item, err := h.service.Restore(id, businessID)
	if errors.Is(err, ErrSupplierNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to restore supplier")
		return
	}
	response.Success(c, http.StatusOK, item)
}

func (h *Handler) RecordPayment(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	var req paymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	item, err := h.service.RecordPayment(id, businessID, req.Amount, req.Note)
	if errors.Is(err, ErrInvalidPayment) || errors.Is(err, ErrPaymentExceedsBalance) {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, ErrSupplierNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to record supplier payment")
		return
	}
	response.Success(c, http.StatusOK, item)
}

// GetScorecard returns the delivery, price, and quality scorecard for a
// supplier over a rolling window of whole months, ending with the current one.
func (h *Handler) GetScorecard(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	months := 6
	if raw := strings.TrimSpace(c.Query("months")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, ErrInvalidScorecardRange.Error())
			return
		}
		months = parsed
	}

	card, err := h.service.GetScorecard(c.Request.Context(), businessID, id, months, time.Now().UTC())
	switch {
	case errors.Is(err, ErrSupplierNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrInvalidScorecardRange):
		response.Error(c, http.StatusBadRequest, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, "failed to load supplier scorecard")
	default:
		response.Success(c, http.StatusOK, card)
	}
}

// UpdateQuality stores the manual quality rating. A rating of zero clears it.
func (h *Handler) UpdateQuality(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	var req qualityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if req.Rating == nil {
		response.Error(c, http.StatusBadRequest, ErrInvalidQualityRating.Error())
		return
	}

	item, err := h.service.UpdateQuality(id, businessID, *req.Rating, req.Note)
	switch {
	case errors.Is(err, ErrInvalidQualityRating):
		response.Error(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrSupplierNotFound):
		response.Error(c, http.StatusNotFound, err.Error())
	case err != nil:
		response.Error(c, http.StatusInternalServerError, "failed to update supplier quality")
	default:
		response.Success(c, http.StatusOK, item)
	}
}

func (h *Handler) ListPayments(c *gin.Context) {
	businessID, id, ok := businessAndID(c)
	if !ok {
		return
	}
	items, err := h.service.ListPayments(id, businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list supplier payments")
		return
	}
	response.Success(c, http.StatusOK, items)
}
