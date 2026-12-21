package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseOriginsAllowsLocalOriginsOutsideProduction(t *testing.T) {
	got := parseOrigins("https://app.example.com, https://admin.example.com", false)
	want := []string{
		"https://app.example.com",
		"https://admin.example.com",
		"http://localhost:3000",
		"http://127.0.0.1:3000",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("origins = %v, want %v", got, want)
	}
}

func TestParseOriginsRestrictsToConfiguredOriginsInProduction(t *testing.T) {
	got := parseOrigins("https://app.example.com", true)
	want := []string{"https://app.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("origins = %v, want %v", got, want)
	}
}

func TestParseOriginsDeduplicatesAndTrims(t *testing.T) {
	got := parseOrigins("https://app.example.com, https://app.example.com ,", true)
	want := []string{"https://app.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("origins = %v, want %v", got, want)
	}
}

func TestLoadNormalizesAppEnv(t *testing.T) {
	t.Setenv("APP_ENV", " Production ")
	cfg := Load()
	if cfg.AppEnv != "production" {
		t.Fatalf("APP_ENV = %q, want %q", cfg.AppEnv, "production")
	}
	if !cfg.IsProduction() {
		t.Fatal("expected production mode")
	}
}

func TestLoadReadsIntegrationLimits(t *testing.T) {
	t.Setenv("API_RATE_LIMIT_PER_MINUTE", "45")
	t.Setenv("WEBHOOK_MAX_ATTEMPTS", "9")
	cfg := Load()
	if cfg.APIRateLimitPerMinute != 45 || cfg.WebhookMaxAttempts != 9 {
		t.Fatalf("integration limits = %d/%d, want 45/9", cfg.APIRateLimitPerMinute, cfg.WebhookMaxAttempts)
	}
}

func TestIsProductionNormalizesAppEnv(t *testing.T) {
	for _, env := range []string{"production", "Production", " PRODUCTION "} {
		if !(&Config{AppEnv: env}).IsProduction() {
			t.Fatalf("APP_ENV %q was not treated as production", env)
		}
	}
}

func TestValidateRejectsUnknownAppEnv(t *testing.T) {
	for _, env := range []string{"", "prod", "Producton", "live"} {
		if err := (&Config{AppEnv: env}).Validate(); err == nil {
			t.Fatalf("APP_ENV %q was accepted, want a validation error", env)
		}
	}
}

func TestValidateAllowsKnownNonProductionEnvs(t *testing.T) {
	for _, env := range []string{"development", "test", "staging", "Staging"} {
		if err := (&Config{AppEnv: env}).Validate(); err != nil {
			t.Fatalf("APP_ENV %q rejected: %v", env, err)
		}
	}
}

func TestEmailFromPrefersResendFrom(t *testing.T) {
	cfg := &Config{ResendFrom: "resend@example.com", SMTPFrom: "smtp@example.com"}
	if got := cfg.EmailFrom(); got != "resend@example.com" {
		t.Fatalf("EmailFrom = %q, want resend@example.com", got)
	}

	cfg.ResendFrom = " "
	if got := cfg.EmailFrom(); got != "smtp@example.com" {
		t.Fatalf("EmailFrom fallback = %q, want smtp@example.com", got)
	}
}

func TestEmailConfigured(t *testing.T) {
	if (&Config{}).EmailConfigured() {
		t.Fatal("empty config must not report a delivery transport")
	}
	if !(&Config{ResendAPIKey: "re_123"}).EmailConfigured() {
		t.Fatal("Resend must count as a delivery transport")
	}
	if !(&Config{SMTPHost: "smtp.example.com"}).EmailConfigured() {
		t.Fatal("SMTP must count as a delivery transport")
	}
}

// productionConfig returns a configuration that satisfies every production
// requirement except the email settings each test overrides.
func productionConfig() *Config {
	return &Config{
		AppEnv:         productionEnv,
		JWTSecret:      strings.Repeat("x", 32),
		DBPassword:     "strong-password",
		DBSSLMode:      "require",
		FrontendURL:    "https://app.example.com",
		FrontendURLSet: true,
		ResendAPIKey:   "re_123",
		ResendFrom:     "Business OS <no-reply@example.com>",
		SMTPFrom:       defaultEmailFrom,
	}
}

func TestValidateAcceptsResendInProduction(t *testing.T) {
	if err := productionConfig().Validate(); err != nil {
		t.Fatalf("Resend configuration rejected: %v", err)
	}
}

func TestValidateAcceptsSMTPInProduction(t *testing.T) {
	cfg := productionConfig()
	cfg.ResendAPIKey = ""
	cfg.ResendFrom = ""
	cfg.SMTPHost = "smtp.example.com"
	cfg.SMTPFrom = "Business OS <no-reply@example.com>"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("SMTP configuration rejected: %v", err)
	}
}

func TestValidateRequiresEmailTransportInProduction(t *testing.T) {
	cfg := productionConfig()
	cfg.ResendAPIKey = ""
	cfg.SMTPHost = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("production without Resend or SMTP was accepted")
	}
}

func TestValidateRejectsPlaceholderSenderInProduction(t *testing.T) {
	cfg := productionConfig()
	cfg.ResendFrom = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("production with the development sender address was accepted")
	}
}

// TestLoadAcceptsDarajaEnvAliases ensures deployments that use Safaricom's
// DARAJA_* names do not need to rename their environment variables.
func TestLoadAcceptsDarajaEnvAliases(t *testing.T) {
	for _, key := range []string{
		"MPESA_CONSUMER_KEY", "MPESA_CONSUMER_SECRET", "MPESA_PASSKEY",
		"MPESA_SHORTCODE", "MPESA_BASE_URL", "MPESA_STK_CALLBACK_URL",
		"MPESA_CALLBACK_SECRET", "BACKEND_URL",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("DARAJA_CONSUMER_KEY", "daraja-key")
	t.Setenv("DARAJA_CONSUMER_SECRET", "daraja-secret")
	t.Setenv("DARAJA_PASSKEY", "daraja-passkey")
	t.Setenv("DARAJA_SHORTCODE", "174379")
	t.Setenv("DARAJA_BASE_URL", "https://sandbox.safaricom.co.ke")
	t.Setenv("DARAJA_CALLBACK_URL", "https://api.example.com/api/v1/mpesa/callback")

	cfg := Load()
	if cfg.MpesaConsumerKey != "daraja-key" || cfg.MpesaConsumerSecret != "daraja-secret" {
		t.Fatalf("credentials = %q/%q, want the DARAJA_* values", cfg.MpesaConsumerKey, cfg.MpesaConsumerSecret)
	}
	if cfg.MpesaPasskey != "daraja-passkey" || cfg.MpesaShortCode != "174379" {
		t.Fatalf("passkey/shortcode = %q/%q, want the DARAJA_* values", cfg.MpesaPasskey, cfg.MpesaShortCode)
	}
	if cfg.MpesaBaseURL != "https://sandbox.safaricom.co.ke" {
		t.Fatalf("base URL = %q, want the DARAJA_BASE_URL value", cfg.MpesaBaseURL)
	}
	if cfg.BackendURL != "https://api.example.com" {
		t.Fatalf("backend URL = %q, want the DARAJA_CALLBACK_URL origin", cfg.BackendURL)
	}
	if cfg.MpesaCallbackSecret == "" {
		t.Fatal("callback secret was not derived from the Daraja credentials")
	}
}

// TestLoadPrefersCanonicalMpesaEnv documents that MPESA_* wins over DARAJA_*.
func TestLoadPrefersCanonicalMpesaEnv(t *testing.T) {
	t.Setenv("MPESA_CONSUMER_KEY", "canonical-key")
	t.Setenv("DARAJA_CONSUMER_KEY", "alias-key")
	t.Setenv("BACKEND_URL", "https://api.example.com")
	t.Setenv("DARAJA_CALLBACK_URL", "https://other.example.com/callback")

	cfg := Load()
	if cfg.MpesaConsumerKey != "canonical-key" {
		t.Fatalf("consumer key = %q, want the MPESA_* value", cfg.MpesaConsumerKey)
	}
	if cfg.BackendURL != "https://api.example.com" {
		t.Fatalf("backend URL = %q, want the BACKEND_URL value", cfg.BackendURL)
	}
}

func TestURLOriginRejectsInvalidValues(t *testing.T) {
	for _, raw := range []string{"", "not a url", "ftp://example.com", "/relative/path"} {
		if got := urlOrigin(raw); got != "" {
			t.Fatalf("urlOrigin(%q) = %q, want empty", raw, got)
		}
	}
	if got := urlOrigin("https://api.example.com/some/path?x=1"); got != "https://api.example.com" {
		t.Fatalf("urlOrigin = %q, want the origin only", got)
	}
}

func TestDeriveCallbackSecretIsStableAndDistinct(t *testing.T) {
	first := deriveCallbackSecret("key", "secret")
	if first == "" || first != deriveCallbackSecret("key", "secret") {
		t.Fatal("derived callback secret must be stable and non-empty")
	}
	if first == deriveCallbackSecret("key", "other-secret") {
		t.Fatal("different credentials must derive different callback secrets")
	}
	if deriveCallbackSecret("key", "") != "" {
		t.Fatal("missing consumer secret must not derive a callback secret")
	}
}

// TestParseCSVTrimsAndDropsEmptyValues documents its scenario and asserts the expected audit behaviour.
func TestParseCSVTrimsAndDropsEmptyValues(t *testing.T) {
	got := parseCSV(" 10.0.0.0/8, ,192.168.1.0/24,")
	want := []string{"10.0.0.0/8", "192.168.1.0/24"}
	if len(got) != len(want) {
		t.Fatalf("parseCSV length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseCSV[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestParseIntList(t *testing.T) {
	got := parseIntList("14, 1,7,7,bad,-3")
	want := []int{1, 7, 14}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if fallback := parseIntList("none"); len(fallback) == 0 {
		t.Fatal("expected a fallback cadence for invalid input")
	}
}

func TestParseDuration(t *testing.T) {
	if d := parseDuration("12h", time.Hour); d != 12*time.Hour {
		t.Fatalf("got %v, want 12h", d)
	}
	if d := parseDuration("nonsense", time.Hour); d != time.Hour {
		t.Fatalf("got %v, want fallback 1h", d)
	}
}
