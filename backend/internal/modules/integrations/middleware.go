package integrations

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	sharedmw "github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ContextAPIKeyKey stores the authenticated *APIKey on the gin context.
const ContextAPIKeyKey = "api_key"

// DefaultRateLimitPerMinute caps public API requests per key when config is unset.
const DefaultRateLimitPerMinute = 120

// APIKeyAuthenticator resolves a presented token to an active business-scoped key.
type APIKeyAuthenticator interface {
	AuthenticateAPIKey(token string) (*APIKey, error)
}

type rateWindow struct {
	start time.Time
	count int
}

// RateLimiter enforces a fixed per-minute window per API key. Windows are
// tracked in memory per API instance; deployments with several instances use
// per-instance limits.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	now     func() time.Time
	windows map[uuid.UUID]*rateWindow
}

// NewRateLimiter builds a fixed-window limiter allowing limit requests per
// key per aligned UTC minute. Non-positive limits fall back to the default.
func NewRateLimiter(limit int) *RateLimiter {
	if limit < 1 {
		limit = DefaultRateLimitPerMinute
	}
	return &RateLimiter{
		limit:   limit,
		now:     func() time.Time { return time.Now().UTC() },
		windows: make(map[uuid.UUID]*rateWindow),
	}
}

// Allow records one request for keyID and reports whether it fits the window.
// It returns the remaining requests and the time the window resets.
func (rl *RateLimiter) Allow(keyID uuid.UUID) (bool, int, time.Time) {
	now := rl.now()
	windowStart := now.Truncate(time.Minute)
	reset := windowStart.Add(time.Minute)

	rl.mu.Lock()
	defer rl.mu.Unlock()
	if len(rl.windows) > 4096 {
		for id, window := range rl.windows {
			if !window.start.Equal(windowStart) {
				delete(rl.windows, id)
			}
		}
	}
	window, ok := rl.windows[keyID]
	if !ok || !window.start.Equal(windowStart) {
		window = &rateWindow{start: windowStart}
		rl.windows[keyID] = window
	}
	if window.count >= rl.limit {
		return false, 0, reset
	}
	window.count++
	return true, rl.limit - window.count, reset
}

func (rl *RateLimiter) retryAfter(reset time.Time) int {
	seconds := int(math.Ceil(rl.now().Sub(reset).Abs().Seconds()))
	if seconds < 1 {
		return 1
	}
	return seconds
}

func bearerToken(c *gin.Context) string {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header != "" {
		const prefix = "Bearer "
		if len(header) > len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
			return strings.TrimSpace(header[len(prefix):])
		}
		return ""
	}
	return strings.TrimSpace(c.GetHeader("X-API-Key"))
}

// RequireAPIKey authenticates a public API request from its API key and applies
// the per-key rate limit. It sets the API key and business id on the context.
func RequireAPIKey(auth APIKeyAuthenticator, limiter *RateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			response.Error(c, http.StatusUnauthorized, "missing or invalid API key")
			c.Abort()
			return
		}
		key, err := auth.AuthenticateAPIKey(token)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidAPIKey):
				response.Error(c, http.StatusUnauthorized, "invalid API key")
			case errors.Is(err, ErrAPIKeyRevoked), errors.Is(err, ErrAPIKeyExpired):
				response.Error(c, http.StatusUnauthorized, err.Error())
			default:
				response.Error(c, http.StatusInternalServerError, "failed to authenticate API key")
			}
			c.Abort()
			return
		}
		if limiter == nil {
			limiter = NewRateLimiter(DefaultRateLimitPerMinute)
		}
		allowed, remaining, reset := limiter.Allow(key.ID)
		c.Header("X-RateLimit-Limit", strconv.Itoa(limiter.limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		c.Header("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(limiter.retryAfter(reset)))
			response.Error(c, http.StatusTooManyRequests, "API key rate limit exceeded")
			c.Abort()
			return
		}
		c.Set(ContextAPIKeyKey, key)
		c.Set(sharedmw.ContextBusinessIDKey, key.BusinessID.String())
		c.Next()
	}
}

// RequireScope rejects requests whose API key lacks scope.
func RequireScope(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := c.Get(ContextAPIKeyKey)
		if !ok {
			response.Error(c, http.StatusUnauthorized, "missing API key")
			c.Abort()
			return
		}
		key, ok := raw.(*APIKey)
		if !ok || key == nil {
			response.Error(c, http.StatusUnauthorized, "missing API key")
			c.Abort()
			return
		}
		if !key.HasScope(scope) {
			response.Error(c, http.StatusForbidden, "API key is missing required scope: "+scope)
			c.Abort()
			return
		}
		c.Next()
	}
}
