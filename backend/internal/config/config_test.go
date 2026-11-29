package config

import (
	"reflect"
	"strings"
	"testing"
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
