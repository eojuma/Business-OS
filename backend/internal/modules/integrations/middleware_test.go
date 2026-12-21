package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	sharedmw "github.com/businessos/backend/internal/shared/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type fakeAuthenticator struct {
	keys map[string]*APIKey
	err  error
}

func (f fakeAuthenticator) AuthenticateAPIKey(token string) (*APIKey, error) {
	if f.err != nil {
		return nil, f.err
	}
	key, ok := f.keys[token]
	if !ok {
		return nil, ErrInvalidAPIKey
	}
	return key, nil
}

func TestRateLimiterFixedWindow(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 10, 0, time.UTC)
	limiter := NewRateLimiter(2)
	limiter.now = func() time.Time { return now }
	keyID := uuid.New()

	for i := 0; i < 2; i++ {
		allowed, remaining, reset := limiter.Allow(keyID)
		if !allowed {
			t.Fatalf("request %d rejected, want allowed", i+1)
		}
		if remaining != 1-i {
			t.Fatalf("request %d remaining = %d, want %d", i+1, remaining, 1-i)
		}
		wantReset := time.Date(2026, 12, 19, 12, 1, 0, 0, time.UTC)
		if !reset.Equal(wantReset) {
			t.Fatalf("request %d reset = %v, want %v", i+1, reset, wantReset)
		}
	}
	allowed, remaining, reset := limiter.Allow(keyID)
	if allowed || remaining != 0 || !reset.Equal(time.Date(2026, 12, 19, 12, 1, 0, 0, time.UTC)) {
		t.Fatalf("over-limit Allow = (%t, %d, %v), want (false, 0, 12:01)", allowed, remaining, reset)
	}

	// Other keys keep their own windows.
	otherKey := uuid.New()
	if allowed, remaining, _ := limiter.Allow(otherKey); !allowed || remaining != 1 {
		t.Fatalf("other key Allow = (%t, %d), want (true, 1)", allowed, remaining)
	}

	// Next aligned minute resets the key's window.
	now = now.Add(50 * time.Second)
	if allowed, remaining, _ := limiter.Allow(keyID); !allowed || remaining != 1 {
		t.Fatalf("next-window Allow = (%t, %d), want (true, 1)", allowed, remaining)
	}
}

func TestRequireAPIKeyAndScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	businessID := uuid.New()
	key := &APIKey{
		ID:         uuid.New(),
		BusinessID: businessID,
		Scopes:     StringList{ScopeSalesRead},
	}
	auth := fakeAuthenticator{keys: map[string]*APIKey{"valid-token": key}}
	limiter := NewRateLimiter(2)
	var seenBusinessID string
	var seenKeyID uuid.UUID
	router := gin.New()
	group := router.Group("/api/v1/public")
	group.Use(RequireAPIKey(auth, limiter))
	group.GET("/allowed", RequireScope(ScopeSalesRead), func(c *gin.Context) {
		rawBusiness, _ := c.Get(sharedmw.ContextBusinessIDKey)
		seenBusinessID, _ = rawBusiness.(string)
		rawKey, _ := c.Get(ContextAPIKeyKey)
		if stored, ok := rawKey.(*APIKey); ok {
			seenKeyID = stored.ID
		}
		c.Status(http.StatusOK)
	})
	group.GET("/forbidden", RequireScope(ScopeAnalyticsRead), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	t.Run("missing key", func(t *testing.T) {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/allowed", nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("unexpected auth error", func(t *testing.T) {
		router := gin.New()
		group := router.Group("/")
		group.Use(RequireAPIKey(fakeAuthenticator{err: errors.New("db down")}, NewRateLimiter(1)))
		group.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
		req.Header.Set("X-API-Key", "whatever")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("revoked and expired errors map to 401", func(t *testing.T) {
		for _, authErr := range []error{ErrInvalidAPIKey, ErrAPIKeyRevoked, ErrAPIKeyExpired} {
			router := gin.New()
			group := router.Group("/")
			group.Use(RequireAPIKey(fakeAuthenticator{err: authErr}, NewRateLimiter(1)))
			group.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
			req.Header.Set("Authorization", "Bearer bad-token")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("%v status = %d, want 401", authErr, w.Code)
			}
		}
	})

	t.Run("bearer auth sets context and headers", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/allowed", nil)
		req.Header.Set("Authorization", "Bearer valid-token")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
		}
		if seenBusinessID != businessID.String() || seenKeyID != key.ID {
			t.Fatalf("context business=%q key=%v, want %q/%v", seenBusinessID, seenKeyID, businessID, key.ID)
		}
		if w.Header().Get("X-RateLimit-Limit") != "2" {
			t.Fatalf("X-RateLimit-Limit = %q, want 2", w.Header().Get("X-RateLimit-Limit"))
		}
		if w.Header().Get("X-RateLimit-Remaining") != "1" {
			t.Fatalf("X-RateLimit-Remaining = %q, want 1", w.Header().Get("X-RateLimit-Remaining"))
		}
		if _, err := strconv.ParseInt(w.Header().Get("X-RateLimit-Reset"), 10, 64); err != nil {
			t.Fatalf("X-RateLimit-Reset invalid: %q", w.Header().Get("X-RateLimit-Reset"))
		}
	})

	t.Run("scope missing is 403", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/forbidden", nil)
		req.Header.Set("X-API-Key", "valid-token")
		limiter.now = func() time.Time { return time.Now().UTC().Add(time.Minute) }
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", w.Code)
		}
	})

	t.Run("rate limit exceeded is 429", func(t *testing.T) {
		now := time.Date(2026, 12, 19, 12, 0, 50, 0, time.UTC)
		limiter.now = func() time.Time { return now }
		newKey := &APIKey{ID: uuid.New(), BusinessID: businessID, Scopes: StringList{ScopeSalesRead}}
		auth := fakeAuthenticator{keys: map[string]*APIKey{"limited": newKey}}
		router := gin.New()
		group := router.Group("/")
		group.Use(RequireAPIKey(auth, limiter))
		group.GET("/x", RequireScope(ScopeSalesRead), func(c *gin.Context) { c.Status(http.StatusOK) })
		for i := 0; i < 2; i++ {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
			req.Header.Set("X-API-Key", "limited")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("request %d status = %d, want 200", i+1, w.Code)
			}
		}
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/x", nil)
		req.Header.Set("X-API-Key", "limited")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429", w.Code)
		}
		if w.Header().Get("Retry-After") != "10" {
			t.Fatalf("Retry-After = %q, want 10", w.Header().Get("Retry-After"))
		}
		if w.Header().Get("X-RateLimit-Remaining") != "0" {
			t.Fatalf("X-RateLimit-Remaining = %q, want 0", w.Header().Get("X-RateLimit-Remaining"))
		}
		var body struct {
			Success bool   `json:"success"`
			Error   string `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Success || !strings.Contains(body.Error, "rate limit") {
			t.Fatalf("429 body = %s, err=%v", w.Body.String(), err)
		}
	})
}
