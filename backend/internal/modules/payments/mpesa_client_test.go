package payments

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/businessos/backend/internal/config"
)

// A non-JSON error body, such as a proxy HTML page, must be classified by its
// HTTP status. A 4xx is a definitive rejection; a 5xx stays ambiguous because
// the gateway may still have accepted the request.
func TestMpesaClientClassifiesUndecodableErrorBodies(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   error
	}{
		{"client error", http.StatusBadRequest, ErrTransactionFailed},
		{"server error", http.StatusBadGateway, ErrTransactionAmbiguous},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "oauth") {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"access_token":"token","expires_in":"3599"}`))
					return
				}
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte("<html><body>upstream error</body></html>"))
			}))
			defer srv.Close()

			client := &mpesaClient{
				cfg: &config.Config{
					MpesaConsumerKey:    "key",
					MpesaConsumerSecret: "secret",
				},
				httpClient: srv.Client(),
				baseURL:    srv.URL,
			}

			if _, err := client.InitiateSTKPush(context.Background(), DarajaSTKPushRequest{}); !errors.Is(err, tc.want) {
				t.Fatalf("STK error = %v, want %v", err, tc.want)
			}
			if _, err := client.InitiateB2CPayout(context.Background(), DarajaB2CRequest{}); !errors.Is(err, tc.want) {
				t.Fatalf("B2C error = %v, want %v", err, tc.want)
			}
		})
	}
}
