package sales

import (
	"errors"
	"net/http"
	"time"

	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

type saleItemRequest struct {
	ProductID string `json:"product_id" binding:"required,uuid"`
	Quantity  int64  `json:"quantity" binding:"required,gt=0"`
}

type walkInRequest struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Email string `json:"email"`
}

type createSaleRequest struct {
	CustomerID     *string           `json:"customer_id"`
	LocationID     *string           `json:"location_id"`
	WalkIn         *walkInRequest    `json:"walk_in"`
	SaleType       string            `json:"sale_type"`
	Discount       int64             `json:"discount"`
	PromoCode      string            `json:"promo_code"`
	LoyaltyPoints  int64             `json:"loyalty_points"`
	Note           string            `json:"note"`
	DueDate        *string           `json:"due_date"`
	ValidUntil     *string           `json:"valid_until"`
	OverrideCredit bool              `json:"override_credit"`
	Items          []saleItemRequest `json:"items" binding:"required,min=1"`
}

type convertQuotationRequest struct {
	SaleType       string  `json:"sale_type"`
	DueDate        *string `json:"due_date"`
	OverrideCredit bool    `json:"override_credit"`
}

type updateStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

func parseCreateSaleRequest(c *gin.Context, businessID uuid.UUID) (CreateSaleInput, bool) {
	var req createSaleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return CreateSaleInput{}, false
	}

	var locationID *uuid.UUID
	if req.LocationID != nil && *req.LocationID != "" {
		parsed, err := uuid.Parse(*req.LocationID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return CreateSaleInput{}, false
		}
		locationID = &parsed
	}

	var customerID *uuid.UUID
	if req.CustomerID != nil {
		parsed, err := uuid.Parse(*req.CustomerID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid customer_id")
			return CreateSaleInput{}, false
		}
		customerID = &parsed
	}

	items := make([]SaleItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		productID, err := uuid.Parse(item.ProductID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid product_id")
			return CreateSaleInput{}, false
		}
		items = append(items, SaleItemInput{
			ProductID: productID,
			Quantity:  item.Quantity,
		})
	}

	var dueDate *time.Time
	if req.DueDate != nil && *req.DueDate != "" {
		parsed, err := parseSaleDate(*req.DueDate)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid due_date")
			return CreateSaleInput{}, false
		}
		dueDate = &parsed
	}

	var validUntil *time.Time
	if req.ValidUntil != nil && *req.ValidUntil != "" {
		parsed, err := parseSaleDate(*req.ValidUntil)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid valid_until")
			return CreateSaleInput{}, false
		}
		validUntil = &parsed
	}

	var walkIn *WalkInCustomerInput
	if req.WalkIn != nil {
		walkIn = &WalkInCustomerInput{
			Name:  req.WalkIn.Name,
			Phone: req.WalkIn.Phone,
			Email: req.WalkIn.Email,
		}
	}

	return CreateSaleInput{
		BusinessID:     businessID,
		CustomerID:     customerID,
		LocationID:     locationID,
		WalkIn:         walkIn,
		SaleType:       SaleType(req.SaleType),
		Discount:       req.Discount,
		PromoCode:      req.PromoCode,
		LoyaltyPoints:  req.LoyaltyPoints,
		Note:           req.Note,
		InvoiceDueDate: dueDate,
		ValidUntil:     validUntil,
		OverrideCredit: req.OverrideCredit,
		Items:          items,
	}, true
}

func writeSaleWriteError(c *gin.Context, err error) {
	var pricingErr *PricingError
	switch {
	case errors.As(err, &pricingErr):
		response.Error(c, http.StatusBadRequest, pricingErr.Error())
	case errors.Is(err, pricing.ErrPromoExhausted), errors.Is(err, pricing.ErrInsufficientLoyaltyPoints):
		response.Error(c, http.StatusConflict, err.Error())
	case errors.Is(err, ErrEmptySale),
		errors.Is(err, ErrProductNotFound),
		errors.Is(err, ErrInsufficientStock),
		errors.Is(err, ErrCreditLimitExceeded),
		errors.Is(err, ErrCreditHold),
		errors.Is(err, ErrInvalidSaleItem),
		errors.Is(err, ErrInvalidDiscount),
		errors.Is(err, ErrInvalidSaleType),
		errors.Is(err, ErrCreditNeedsCustomer),
		errors.Is(err, ErrCustomerResolveFailed):
		response.Error(c, http.StatusBadRequest, err.Error())
	default:
		response.Error(c, http.StatusInternalServerError, "failed to record sale")
	}
}

func (h *Handler) Create(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	input, ok := parseCreateSaleRequest(c, businessID)
	if !ok {
		return
	}

	sale, err := h.service.CreateSale(input)
	if err != nil {
		writeSaleWriteError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, sale)
}

// Preview prices a sale without persisting it. Invalid promo codes and loyalty
// requests return validation messages in the quote rather than an HTTP error.
func (h *Handler) Preview(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	input, ok := parseCreateSaleRequest(c, businessID)
	if !ok {
		return
	}
	quote, err := h.service.Preview(input)
	if err != nil {
		switch {
		case errors.Is(err, ErrEmptySale),
			errors.Is(err, ErrProductNotFound),
			errors.Is(err, ErrInvalidSaleItem),
			errors.Is(err, ErrInvalidSaleType),
			errors.Is(err, ErrCreditNeedsCustomer):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to preview sale")
		}
		return
	}
	response.Success(c, http.StatusOK, quote)
}

func (h *Handler) Get(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid sale id")
		return
	}

	sale, err := h.service.Get(id, businessID)
	if err != nil {
		response.Error(c, http.StatusNotFound, "sale not found")
		return
	}

	response.Success(c, http.StatusOK, sale)
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	filter := ListFilter{
		SaleType: SaleType(c.Query("type")),
		Status:   QuotationStatus(c.Query("status")),
	}
	if raw := c.Query("location_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid location_id")
			return
		}
		filter.LocationID = &id
	}

	sales, err := h.service.List(businessID, filter)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidSaleType), errors.Is(err, ErrInvalidStatusFilter):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to list sales")
		}
		return
	}

	response.Success(c, http.StatusOK, sales)
}

// Convert turns an accepted/draft/sent quotation into a cash or credit sale.
func (h *Handler) Convert(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid sale id")
		return
	}

	var req convertQuotationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	var dueDate *time.Time
	if req.DueDate != nil && *req.DueDate != "" {
		parsed, err := parseSaleDate(*req.DueDate)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid due_date")
			return
		}
		dueDate = &parsed
	}

	sale, err := h.service.ConvertQuotation(id, businessID, ConvertInput{
		SaleType:       SaleType(req.SaleType),
		InvoiceDueDate: dueDate,
		OverrideCredit: req.OverrideCredit,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrQuotationNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrAlreadyConverted):
			response.Error(c, http.StatusConflict, err.Error())
		case errors.Is(err, ErrQuotationExpired):
			response.Error(c, http.StatusConflict, err.Error())
		case errors.Is(err, ErrNotAQuotation), errors.Is(err, ErrInvalidSaleType),
			errors.Is(err, ErrCreditNeedsCustomer), errors.Is(err, ErrEmptySale), errors.Is(err, ErrCreditHold):
			response.Error(c, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrInsufficientStock):
			response.Error(c, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrCreditLimitExceeded):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to convert quotation")
		}
		return
	}

	response.Success(c, http.StatusCreated, sale)
}

// UpdateStatus advances a quotation through its lifecycle.
func (h *Handler) UpdateStatus(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid sale id")
		return
	}

	var req updateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	sale, err := h.service.UpdateQuotationStatus(id, businessID, QuotationStatus(req.Status))
	if err != nil {
		switch {
		case errors.Is(err, ErrQuotationNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrAlreadyConverted), errors.Is(err, ErrQuotationExpired):
			response.Error(c, http.StatusConflict, err.Error())
		case errors.Is(err, ErrNotAQuotation), errors.Is(err, ErrInvalidStatusTransition):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to update quotation status")
		}
		return
	}

	response.Success(c, http.StatusOK, sale)
}

// parseSaleDate accepts an RFC3339 timestamp or a date-only value.
func parseSaleDate(value string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, err
	}
	// A date-only due date means the whole calendar day, not its midnight.
	return parsed.Add(24*time.Hour - time.Nanosecond), nil
}

type returnLineRequest struct {
	SaleLineItemID string `json:"sale_line_item_id" binding:"required,uuid"`
	Quantity       int64  `json:"quantity" binding:"required,gt=0"`
}

type createReturnRequest struct {
	RefundMethod string              `json:"refund_method" binding:"required"`
	Restock      *bool               `json:"restock"`
	Note         string              `json:"note"`
	Items        []returnLineRequest `json:"items" binding:"required,min=1"`
}

// CreateReturn records a customer return against a sale.
func (h *Handler) CreateReturn(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	saleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid sale id")
		return
	}

	var req createReturnRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]ReturnLineInput, 0, len(req.Items))
	for _, item := range req.Items {
		lineID, err := uuid.Parse(item.SaleLineItemID)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid sale_line_item_id")
			return
		}
		items = append(items, ReturnLineInput{SaleLineItemID: lineID, Quantity: item.Quantity})
	}

	restock := true
	if req.Restock != nil {
		restock = *req.Restock
	}

	ret, err := h.service.CreateReturn(saleID, businessID, CreateReturnInput{
		RefundMethod: RefundMethod(req.RefundMethod),
		Restock:      restock,
		Note:         req.Note,
		Items:        items,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotReturnableSale):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrInvalidRefundMethod), errors.Is(err, ErrInvalidReturnItem),
			errors.Is(err, ErrOverReturn), errors.Is(err, ErrCreditNoteExceedsBalance):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to record return")
		}
		return
	}

	response.Success(c, http.StatusCreated, ret)
}

// ListReturns lists returns, optionally scoped by sale_id.
func (h *Handler) ListReturns(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	var saleID *uuid.UUID
	if raw := c.Query("sale_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid sale_id")
			return
		}
		saleID = &parsed
	}

	returns, err := h.service.ListReturns(businessID, saleID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list returns")
		return
	}
	response.Success(c, http.StatusOK, returns)
}

// GetReturn returns a single return with its items.
func (h *Handler) GetReturn(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid return id")
		return
	}

	ret, err := h.service.GetReturn(id, businessID)
	if err != nil {
		if errors.Is(err, ErrReturnNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to fetch return")
		return
	}
	response.Success(c, http.StatusOK, ret)
}
