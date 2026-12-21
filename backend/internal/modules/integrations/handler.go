package integrations

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	sharedmw "github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler exposes API key and webhook management endpoints.
type Handler struct {
	service Service
}

// NewHandler builds the management handler for svc.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

type createAPIKeyRequest struct {
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	ExpiresAt *string  `json:"expires_at"`
}

type createWebhookRequest struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Active *bool    `json:"active"`
}

type updateWebhookRequest struct {
	URL    *string   `json:"url"`
	Events *[]string `json:"events"`
	Active *bool     `json:"active"`
}

func currentUserID(c *gin.Context) *uuid.UUID {
	raw, ok := c.Get(sharedmw.ContextUserIDKey)
	if !ok {
		return nil
	}
	switch value := raw.(type) {
	case string:
		if id, err := uuid.Parse(value); err == nil {
			return &id
		}
	case uuid.UUID:
		if value != uuid.Nil {
			return &value
		}
	case *uuid.UUID:
		if value != nil && *value != uuid.Nil {
			return value
		}
	}
	return nil
}

func pathID(c *gin.Context, message string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, message)
		return uuid.Nil, false
	}
	return id, true
}

func queryPageLimit(c *gin.Context) (int, int, bool) {
	page := 1
	if raw := c.Query("page"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 {
			response.Error(c, http.StatusBadRequest, "invalid page")
			return 0, 0, false
		}
		page = value
	}
	limit := 20
	if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			response.Error(c, http.StatusBadRequest, "invalid limit")
			return 0, 0, false
		}
		limit = value
	}
	return page, limit, true
}

// CreateAPIKey issues a business-scoped key and returns its token exactly once.
func (h *Handler) CreateAPIKey(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	var req createAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, *req.ExpiresAt)
		if err != nil {
			response.Error(c, http.StatusBadRequest, ErrInvalidAPIKeyExpiry.Error())
			return
		}
		expiresAt = &parsed
	}
	key, token, err := h.service.CreateAPIKey(businessID, currentUserID(c), CreateAPIKeyInput{
		Name:      req.Name,
		Scopes:    req.Scopes,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidAPIKeyName) || errors.Is(err, ErrInvalidScope) || errors.Is(err, ErrInvalidAPIKeyExpiry) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to create API key")
		return
	}
	response.Success(c, http.StatusCreated, gin.H{"api_key": key, "token": token})
}

// ListAPIKeys returns the business's API keys without token secrets.
func (h *Handler) ListAPIKeys(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	keys, err := h.service.ListAPIKeys(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list API keys")
		return
	}
	response.Success(c, http.StatusOK, keys)
}

// RotateAPIKey revokes the key and returns a replacement with the same scopes.
func (h *Handler) RotateAPIKey(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid API key id")
	if !ok {
		return
	}
	key, token, err := h.service.RotateAPIKey(id, businessID)
	if err != nil {
		switch {
		case errors.Is(err, ErrAPIKeyNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrAPIKeyRevoked):
			response.Error(c, http.StatusConflict, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to rotate API key")
		}
		return
	}
	response.Success(c, http.StatusCreated, gin.H{"api_key": key, "token": token})
}

// RevokeAPIKey permanently disables a key.
func (h *Handler) RevokeAPIKey(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid API key id")
	if !ok {
		return
	}
	if err := h.service.RevokeAPIKey(id, businessID); err != nil {
		if errors.Is(err, ErrAPIKeyNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to revoke API key")
		return
	}
	c.Status(http.StatusNoContent)
}

// CreateWebhook registers a webhook subscription and returns its signing
// secret exactly once.
func (h *Handler) CreateWebhook(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	var req createWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	sub, secret, err := h.service.CreateSubscription(businessID, currentUserID(c), SubscriptionInput{
		URL:    req.URL,
		Events: req.Events,
		Active: req.Active,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidWebhookURL) || errors.Is(err, ErrInvalidWebhookEvents) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to create webhook subscription")
		return
	}
	response.Success(c, http.StatusCreated, gin.H{"subscription": sub, "secret": secret})
}

// ListWebhooks returns the business's webhook subscriptions without secrets.
func (h *Handler) ListWebhooks(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	subs, err := h.service.ListSubscriptions(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list webhook subscriptions")
		return
	}
	response.Success(c, http.StatusOK, subs)
}

// UpdateWebhook changes a subscription URL, event filter or active flag.
func (h *Handler) UpdateWebhook(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid webhook id")
	if !ok {
		return
	}
	var req updateWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	update := SubscriptionUpdate{URL: req.URL, Active: req.Active}
	if req.Events != nil {
		eventsList := make([]string, len(*req.Events))
		copy(eventsList, *req.Events)
		update.Events = eventsList
	}
	sub, err := h.service.UpdateSubscription(id, businessID, update)
	if err != nil {
		switch {
		case errors.Is(err, ErrSubscriptionNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrInvalidWebhookURL), errors.Is(err, ErrInvalidWebhookEvents):
			response.Error(c, http.StatusBadRequest, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to update webhook subscription")
		}
		return
	}
	response.Success(c, http.StatusOK, sub)
}

// DeleteWebhook removes a webhook subscription and its delivery logs.
func (h *Handler) DeleteWebhook(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid webhook id")
	if !ok {
		return
	}
	if err := h.service.DeleteSubscription(id, businessID); err != nil {
		if errors.Is(err, ErrSubscriptionNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to delete webhook subscription")
		return
	}
	c.Status(http.StatusNoContent)
}

// RotateWebhookSecret replaces the signing secret and returns it once.
func (h *Handler) RotateWebhookSecret(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid webhook id")
	if !ok {
		return
	}
	sub, secret, err := h.service.RotateSubscriptionSecret(id, businessID)
	if err != nil {
		if errors.Is(err, ErrSubscriptionNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to rotate webhook secret")
		return
	}
	response.Success(c, http.StatusOK, gin.H{"subscription": sub, "secret": secret})
}

// ListDeliveries returns paginated delivery logs for one subscription.
func (h *Handler) ListDeliveries(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid webhook id")
	if !ok {
		return
	}
	page, limit, ok := queryPageLimit(c)
	if !ok {
		return
	}
	deliveries, total, err := h.service.ListDeliveries(businessID, id, page, limit)
	if err != nil {
		if errors.Is(err, ErrSubscriptionNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to list webhook deliveries")
		return
	}
	response.Success(c, http.StatusOK, gin.H{
		"deliveries": deliveries,
		"pagination": gin.H{"page": page, "limit": limit, "total": total},
	})
}

// RetryDelivery requeues one failed delivery.
func (h *Handler) RetryDelivery(c *gin.Context) {
	businessID, err := sharedmw.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	id, ok := pathID(c, "invalid delivery id")
	if !ok {
		return
	}
	delivery, err := h.service.RetryDelivery(id, businessID)
	if err != nil {
		switch {
		case errors.Is(err, ErrDeliveryNotFound):
			response.Error(c, http.StatusNotFound, err.Error())
		case errors.Is(err, ErrDeliveryNotRetryable):
			response.Error(c, http.StatusConflict, err.Error())
		default:
			response.Error(c, http.StatusInternalServerError, "failed to retry webhook delivery")
		}
		return
	}
	response.Success(c, http.StatusOK, delivery)
}
