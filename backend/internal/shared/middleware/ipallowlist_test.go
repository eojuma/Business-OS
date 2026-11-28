package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequireIPAllowlistAllowsListedAndRejectsOthers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequireIPAllowlist([]string{"10.0.0.0/8", "203.0.113.7"}))
	called := false
	router.POST("/callback", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	cases := []struct {
		name       string
		remoteAddr string
		want       int
		wantCalled bool
	}{
		{"cidr member", "10.1.2.3:5555", http.StatusOK, true},
		{"mapped cidr member", "[::ffff:10.1.2.3]:5555", http.StatusOK, true},
		{"exact ip", "203.0.113.7:5555", http.StatusOK, true},
		{"outside", "192.168.1.1:5555", http.StatusForbidden, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/callback", nil)
			req.RemoteAddr = tc.remoteAddr
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if called != tc.wantCalled {
				t.Fatalf("callback invoked = %v, want %v", called, tc.wantCalled)
			}
		})
	}
}

func TestRequireIPAllowlistMappedAddressMatchesIPv6Prefix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequireIPAllowlist([]string{"::/0"}))
	called := false
	router.POST("/callback", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/callback", nil)
	req.RemoteAddr = "[::ffff:203.0.113.7]:5555"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for an IPv6 prefix covering a mapped address", w.Code)
	}
	if !called {
		t.Fatal("a mapped address inside ::/0 must invoke the handler")
	}
}

func TestRequireIPAllowlistEmptyAllowsAll(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequireIPAllowlist(nil))
	called := false
	router.POST("/callback", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/callback", nil)
	req.RemoteAddr = "198.51.100.1:5555"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if !called {
		t.Fatal("an empty allowlist must still invoke the handler")
	}
}

func TestRequireIPAllowlistInvalidEntryFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequireIPAllowlist([]string{"203.0.113.7/33"}))
	called := false
	router.POST("/callback", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/callback", nil)
	req.RemoteAddr = "203.0.113.7:5555"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for an invalid allowlist", w.Code)
	}
	if called {
		t.Fatal("an invalid allowlist must not invoke the handler")
	}
}

func TestRequireIPAllowlistBlankOnlyFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequireIPAllowlist([]string{"", "   ", ","}))
	called := false
	router.POST("/callback", func(c *gin.Context) {
		called = true
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/callback", nil)
	req.RemoteAddr = "203.0.113.7:5555"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 for a blank-only allowlist", w.Code)
	}
	if called {
		t.Fatal("a blank-only allowlist must not invoke the handler")
	}
}
