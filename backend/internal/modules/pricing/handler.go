package pricing

import (
	"errors"
	"net/http"
	"time"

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

type ruleRequest struct {
	Name         string       `json:"name" binding:"required"`
	Scope        Scope        `json:"scope" binding:"required"`
	ProductID    *string      `json:"product_id"`
	Category     string       `json:"category"`
	MinQuantity  int64        `json:"min_quantity"`
	DiscountType DiscountType `json:"discount_type" binding:"required"`
	Value        int64        `json:"value" binding:"required,gt=0"`
	Priority     int          `json:"priority"`
}

type ruleUpdateRequest struct {
	Name         *string       `json:"name"`
	Scope        *Scope        `json:"scope"`
	ProductID    *string       `json:"product_id"`
	Category     *string       `json:"category"`
	MinQuantity  *int64        `json:"min_quantity"`
	DiscountType *DiscountType `json:"discount_type"`
	Value        *int64        `json:"value"`
	Priority     *int          `json:"priority"`
	Active       *bool         `json:"active"`
}

type promoRequest struct {
	Code         string       `json:"code" binding:"required"`
	Description  string       `json:"description"`
	DiscountType DiscountType `json:"discount_type" binding:"required"`
	Value        int64        `json:"value" binding:"required,gt=0"`
	MinSubtotal  int64        `json:"min_subtotal"`
	StartsAt     *string      `json:"starts_at"`
	EndsAt       *string      `json:"ends_at"`
	MaxUses      int64        `json:"max_uses"`
}

type promoUpdateRequest struct {
	Code         *string       `json:"code"`
	Description  *string       `json:"description"`
	DiscountType *DiscountType `json:"discount_type"`
	Value        *int64        `json:"value"`
	MinSubtotal  *int64        `json:"min_subtotal"`
	StartsAt     OptionalTime  `json:"starts_at"`
	EndsAt       OptionalTime  `json:"ends_at"`
	MaxUses      *int64        `json:"max_uses"`
	Active       *bool         `json:"active"`
}

type loyaltySettingsRequest struct {
	Enabled          *bool  `json:"enabled"`
	EarnPointsPer100 *int64 `json:"earn_points_per_100"`
	PointValueCents  *int64 `json:"point_value_cents"`
	MinRedeemPoints  *int64 `json:"min_redeem_points"`
	MaxRedeemPercent *int64 `json:"max_redeem_percent"`
}

func businessID(c *gin.Context) (uuid.UUID, bool) {
	id, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return uuid.Nil, false
	}
	return id, true
}

func parseOptionalTime(value *string) (*time.Time, error) {
	if value == nil || *value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func parseProductID(value *string) (*uuid.UUID, error) {
	if value == nil || *value == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(*value)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (h *Handler) ListRules(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	rules, err := h.service.ListRules(c.Request.Context(), businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list discount rules")
		return
	}
	response.Success(c, http.StatusOK, rules)
}

func (h *Handler) CreateRule(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	var req ruleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	productID, err := parseProductID(req.ProductID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product_id")
		return
	}
	rule, err := h.service.CreateRule(c.Request.Context(), businessID, RuleInput{
		Name:         req.Name,
		Scope:        req.Scope,
		ProductID:    productID,
		Category:     req.Category,
		MinQuantity:  req.MinQuantity,
		DiscountType: req.DiscountType,
		Value:        req.Value,
		Priority:     req.Priority,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidRule) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to create discount rule")
		return
	}
	response.Success(c, http.StatusCreated, rule)
}

func (h *Handler) UpdateRule(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid discount rule id")
		return
	}
	var req ruleUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	productID, err := parseProductID(req.ProductID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product_id")
		return
	}
	rule, err := h.service.UpdateRule(c.Request.Context(), businessID, id, RuleUpdate{
		Name:         req.Name,
		Scope:        req.Scope,
		ProductID:    productID,
		Category:     req.Category,
		MinQuantity:  req.MinQuantity,
		DiscountType: req.DiscountType,
		Value:        req.Value,
		Priority:     req.Priority,
		Active:       req.Active,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			response.Error(c, http.StatusNotFound, "discount rule not found")
		case errors.Is(err, ErrInvalidRule):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to update discount rule")
		}
		return
	}
	response.Success(c, http.StatusOK, rule)
}

func (h *Handler) DeactivateRule(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid discount rule id")
		return
	}
	rule, err := h.service.DeactivateRule(c.Request.Context(), businessID, id)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			response.Error(c, http.StatusNotFound, "discount rule not found")
		case errors.Is(err, ErrInvalidRule):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to deactivate discount rule")
		}
		return
	}
	response.Success(c, http.StatusOK, rule)
}

func (h *Handler) ListPromoCodes(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	promos, err := h.service.ListPromoCodes(c.Request.Context(), businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list promo codes")
		return
	}
	response.Success(c, http.StatusOK, promos)
}

func (h *Handler) CreatePromoCode(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	var req promoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	startsAt, err := parseOptionalTime(req.StartsAt)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid starts_at")
		return
	}
	endsAt, err := parseOptionalTime(req.EndsAt)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid ends_at")
		return
	}
	promo, err := h.service.CreatePromoCode(c.Request.Context(), businessID, PromoInput{
		Code:         req.Code,
		Description:  req.Description,
		DiscountType: req.DiscountType,
		Value:        req.Value,
		MinSubtotal:  req.MinSubtotal,
		StartsAt:     startsAt,
		EndsAt:       endsAt,
		MaxUses:      req.MaxUses,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrPromoCodeExists):
			response.Error(c, http.StatusConflict, err.Error())
		case errors.Is(err, ErrInvalidPromoCode):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to create promo code")
		}
		return
	}
	response.Success(c, http.StatusCreated, promo)
}

func (h *Handler) UpdatePromoCode(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid promo code id")
		return
	}
	var req promoUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	promo, err := h.service.UpdatePromoCode(c.Request.Context(), businessID, id, PromoUpdate{
		Code:         req.Code,
		Description:  req.Description,
		DiscountType: req.DiscountType,
		Value:        req.Value,
		MinSubtotal:  req.MinSubtotal,
		StartsAt:     req.StartsAt,
		EndsAt:       req.EndsAt,
		MaxUses:      req.MaxUses,
		Active:       req.Active,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			response.Error(c, http.StatusNotFound, "promo code not found")
		case errors.Is(err, ErrPromoCodeExists):
			response.Error(c, http.StatusConflict, err.Error())
		case errors.Is(err, ErrInvalidPromoCode):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to update promo code")
		}
		return
	}
	response.Success(c, http.StatusOK, promo)
}

func (h *Handler) DeactivatePromoCode(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid promo code id")
		return
	}
	promo, err := h.service.DeactivatePromoCode(c.Request.Context(), businessID, id)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			response.Error(c, http.StatusNotFound, "promo code not found")
		case errors.Is(err, ErrPromoCodeExists):
			response.Error(c, http.StatusConflict, err.Error())
		case errors.Is(err, ErrInvalidPromoCode):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to deactivate promo code")
		}
		return
	}
	response.Success(c, http.StatusOK, promo)
}

func (h *Handler) GetLoyaltySettings(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	settings, err := h.service.GetLoyaltySettings(c.Request.Context(), businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to load loyalty settings")
		return
	}
	response.Success(c, http.StatusOK, settings)
}

func (h *Handler) UpdateLoyaltySettings(c *gin.Context) {
	businessID, ok := businessID(c)
	if !ok {
		return
	}
	var req loyaltySettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	settings, err := h.service.UpdateLoyaltySettings(c.Request.Context(), businessID, LoyaltySettingsUpdate{
		Enabled:          req.Enabled,
		EarnPointsPer100: req.EarnPointsPer100,
		PointValueCents:  req.PointValueCents,
		MinRedeemPoints:  req.MinRedeemPoints,
		MaxRedeemPercent: req.MaxRedeemPercent,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidLoyaltySettings) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to save loyalty settings")
		return
	}
	response.Success(c, http.StatusOK, settings)
}
