package integrations

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGenerateAPIKey(t *testing.T) {
	token, prefix, hash, err := generateAPIKey()
	if err != nil {
		t.Fatalf("generateAPIKey failed: %v", err)
	}
	if !strings.HasPrefix(token, apiKeyTokenPrefix) {
		t.Fatalf("token %q missing prefix %q", token, apiKeyTokenPrefix)
	}
	if len(prefix) != apiKeyPrefixBytes*2 {
		t.Fatalf("prefix length = %d, want %d", len(prefix), apiKeyPrefixBytes*2)
	}
	if hash == "" || hash == token {
		t.Fatalf("hash = %q, want non-empty digest distinct from token", hash)
	}
	if got := hashAPIKeyToken(token); got != hash {
		t.Fatalf("hashAPIKeyToken = %q, want %q", got, hash)
	}
	parsed, ok := parseAPIKeyPrefix(token)
	if !ok || parsed != prefix {
		t.Fatalf("parseAPIKeyPrefix = (%q, %t), want (%q, true)", parsed, ok, prefix)
	}
	if !apiKeyHashMatches(hash, token) {
		t.Fatal("apiKeyHashMatches rejected the generated token")
	}
	if apiKeyHashMatches(hash, token+"x") {
		t.Fatal("apiKeyHashMatches accepted a modified token")
	}

	otherToken, otherPrefix, otherHash, err := generateAPIKey()
	if err != nil {
		t.Fatalf("second generateAPIKey failed: %v", err)
	}
	if otherToken == token || otherHash == hash || otherPrefix == prefix {
		t.Fatal("generated API keys must be unique")
	}
}

func TestParseAPIKeyPrefixRejectsMalformedTokens(t *testing.T) {
	for _, token := range []string{
		"",
		"bos_",
		"bos_12345678",
		"bos_12345678_",
		"bos_12345678_short",
		"other_12345678_abcdefghijklmnop",
		"bos_1234567_abcdefghijklmnop",
		"bos_123456789_abcdefghijklmnop",
	} {
		if prefix, ok := parseAPIKeyPrefix(token); ok {
			t.Errorf("parseAPIKeyPrefix(%q) = (%q, true), want false", token, prefix)
		}
	}
}

func TestNormalizeScopes(t *testing.T) {
	scopes, err := NormalizeScopes([]string{
		" " + ScopeSalesRead + " ",
		ScopeProductsRead,
		ScopeSalesRead,
	})
	if err != nil {
		t.Fatalf("NormalizeScopes failed: %v", err)
	}
	if len(scopes) != 2 || scopes[0] != ScopeSalesRead || scopes[1] != ScopeProductsRead {
		t.Fatalf("scopes = %v, want deduplicated first-seen order", scopes)
	}
	if _, err := NormalizeScopes(nil); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("empty scopes error = %v, want ErrInvalidScope", err)
	}
	if _, err := NormalizeScopes([]string{ScopeSalesRead, "admin:all"}); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("unknown scope error = %v, want ErrInvalidScope", err)
	}
}

func TestNormalizeEvents(t *testing.T) {
	list, err := normalizeEvents([]string{" sale.created ", "sale.created", "stock.low"})
	if err != nil {
		t.Fatalf("normalizeEvents failed: %v", err)
	}
	if len(list) != 2 || list[0] != "sale.created" || list[1] != "stock.low" {
		t.Fatalf("events = %v, want deduplicated known events", list)
	}
	if _, err := normalizeEvents(nil); !errors.Is(err, ErrInvalidWebhookEvents) {
		t.Fatalf("empty events error = %v, want ErrInvalidWebhookEvents", err)
	}
	if _, err := normalizeEvents([]string{"order.created"}); !errors.Is(err, ErrInvalidWebhookEvents) {
		t.Fatalf("unknown event error = %v, want ErrInvalidWebhookEvents", err)
	}
}

func TestNormalizeExpiry(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	if got, err := normalizeExpiry(nil, now); err != nil || got != nil {
		t.Fatalf("nil expiry = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := normalizeExpiry(&now, now); !errors.Is(err, ErrInvalidAPIKeyExpiry) || got != nil {
		t.Fatalf("current expiry = (%v, %v), want ErrInvalidAPIKeyExpiry", got, err)
	}
	future := now.Add(time.Hour)
	loc := time.FixedZone("EAT", 3*60*60)
	localFuture := future.In(loc)
	got, err := normalizeExpiry(&localFuture, now)
	if err != nil {
		t.Fatalf("future expiry failed: %v", err)
	}
	if got == nil || got.Location() != time.UTC || !got.Equal(future) {
		t.Fatalf("future expiry = %v, want %v in UTC", got, future)
	}
}

func TestValidateWebhookURL(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		requireHTTPS bool
		want         string
		wantErr      bool
	}{
		{"dev allows http localhost", "http://localhost:8080/hook", false, "http://localhost:8080/hook", false},
		{"production allows public https", "https://hooks.example.com/bos?x=1", true, "https://hooks.example.com/bos?x=1", false},
		{"production requires https", "http://hooks.example.com/bos", true, "", true},
		{"production rejects localhost", "https://localhost/hook", true, "", true},
		{"production rejects loopback ip", "https://127.0.0.1/hook", true, "", true},
		{"production rejects ipv6 loopback", "https://[::1]/hook", true, "", true},
		{"production rejects private ip", "https://10.0.0.5/hook", true, "", true},
		{"production rejects link-local", "https://169.254.169.254/latest", true, "", true},
		{"production rejects internal suffix", "https://service.internal/hook", true, "", true},
		{"production rejects local suffix", "https://printer.local/hook", true, "", true},
		{"rejects relative url", "/hook", false, "", true},
		{"rejects unsupported scheme", "ftp://example.com/hook", false, "", true},
		{"rejects credentials", "https://user:pass@example.com/hook", false, "", true},
		{"rejects empty host", "https:///hook", false, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateWebhookURL(tt.raw, tt.requireHTTPS)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateWebhookURL(%q, %t) error = %v, wantErr %t", tt.raw, tt.requireHTTPS, err, tt.wantErr)
			}
			if err != nil && !errors.Is(err, ErrInvalidWebhookURL) {
				t.Fatalf("error = %v, want ErrInvalidWebhookURL", err)
			}
			if got != tt.want {
				t.Fatalf("validateWebhookURL(%q, %t) = %q, want %q", tt.raw, tt.requireHTTPS, got, tt.want)
			}
		})
	}
}

func TestRetryDelaySchedule(t *testing.T) {
	want := []time.Duration{
		30 * time.Second,
		2 * time.Minute,
		10 * time.Minute,
		30 * time.Minute,
		2 * time.Hour,
		6 * time.Hour,
	}
	for i, expected := range want {
		if got := RetryDelay(i + 1); got != expected {
			t.Fatalf("RetryDelay(%d) = %v, want %v", i+1, got, expected)
		}
	}
	if got := RetryDelay(0); got != want[0] {
		t.Fatalf("RetryDelay(0) = %v, want %v", got, want[0])
	}
	if got := RetryDelay(99); got != want[len(want)-1] {
		t.Fatalf("RetryDelay(99) = %v, want %v", got, want[len(want)-1])
	}
}
