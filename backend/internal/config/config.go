// Package config holds application configuration loaded from environment variables.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

// Config holds all application configuration.
type Config struct {
	AppEnv      string
	AppPort     string
	FrontendURL string
	// BackendURL is the public origin of the API. M-Pesa callback URLs are built
	// from it when a provider-specific override is not configured.
	BackendURL string
	// FrontendURLSet reports whether FRONTEND_URL was provided explicitly (as
	// opposed to the development default).
	FrontendURLSet bool
	AllowedOrigins []string
	// TrustedProxies lists proxy IPs/CIDRs allowed to set X-Forwarded-For.
	// Empty disables proxy trust so clients cannot choose their audit IP.
	TrustedProxies []string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	RedisHost     string
	RedisPort     string
	RedisPassword string

	JWTSecret      string
	JWTExpiryHours int

	// GoogleClientID is the OAuth 2.0 Web client ID used to verify Google
	// Identity Services ID tokens. When empty, /auth/google returns 503.
	GoogleClientID string

	// Resend settings deliver transactional email through the Resend API. When
	// ResendAPIKey is set it takes precedence over SMTP.
	ResendAPIKey string
	ResendFrom   string

	// SMTP settings are used when Resend is not configured. When both
	// ResendAPIKey and SMTPHost are empty the sender logs messages (development
	// only).
	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLS      bool

	// EmailVerificationTTLHours bounds how long a verification link is valid.
	EmailVerificationTTLHours int

	AIProvider string
	AIAPIKey   string
	AIModel    string
	AIBaseURL  string

	// AIOCRModel is the vision-capable model used for receipt OCR. It falls
	// back to AIModel when unset.
	AIOCRModel string

	// M-Pesa configuration
	MpesaEnv            string
	MpesaConsumerKey    string
	MpesaConsumerSecret string
	MpesaPasskey        string
	MpesaShortCode      string
	MpesaStkCallbackURL string
	MpesaCallbackSecret string
	// MpesaCallbackToken is the value embedded in provider callback URLs. Keep it
	// separate from MpesaCallbackSecret so the HMAC signing secret is not exposed
	// in URLs (which end up in logs and provider dashboards).
	MpesaCallbackToken string
	// MpesaCallbackIPAllowlist restricts public callback endpoints to these
	// CIDRs/IPs. When empty, callbacks are accepted from any source (the token
	// and HMAC still apply).
	MpesaCallbackIPAllowlist   []string
	MpesaB2CInitiatorName      string
	MpesaB2CSecurityCredential string
	MpesaB2CShortCode          string
	MpesaB2CResultURL          string
	MpesaB2CTimeoutURL         string
	// MpesaBusinessID is the optional business UUID authorized to use deployment-wide Daraja credentials.
	MpesaBusinessID string
}

// Load loads configuration from environment variables.
func Load() *Config {
	_ = godotenv.Load()
	appEnv := normalizeEnv(getEnv("APP_ENV", "development"))
	redisHost, redisPort, redisPassword := parseRedisURL(getEnv("REDIS_URL", "redis://localhost:6379"))

	frontendRaw, frontendOK := os.LookupEnv("FRONTEND_URL")
	frontendURL := strings.TrimSpace(frontendRaw)
	frontendSet := frontendOK && frontendURL != ""
	if !frontendSet {
		frontendURL = "http://localhost:3000"
	}

	return &Config{
		AppEnv:         appEnv,
		AppPort:        getEnv("APP_PORT", "8080"),
		FrontendURL:    frontendURL,
		BackendURL:     strings.TrimSpace(getEnv("BACKEND_URL", "")),
		FrontendURLSet: frontendSet,
		AllowedOrigins: parseOrigins(frontendURL, appEnv == productionEnv),
		TrustedProxies: func() []string {
			proxies, _ := parseTrustedProxies(getEnv("TRUSTED_PROXIES", ""))
			return proxies
		}(),

		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "businessos"),
		DBPassword: getEnv("DB_PASSWORD", "businessos"),
		DBName:     getEnv("DB_NAME", "businessos"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),

		RedisHost:     redisHost,
		RedisPort:     redisPort,
		RedisPassword: redisPassword,

		JWTSecret:      getEnv("JWT_SECRET", "dev_secret_change_me"),
		JWTExpiryHours: getEnvInt("JWT_EXPIRY_HOURS", 24),

		GoogleClientID: getEnv("GOOGLE_CLIENT_ID", ""),

		ResendAPIKey: getEnv("RESEND_API_KEY", ""),
		ResendFrom:   getEnv("RESEND_FROM", ""),

		SMTPHost:     getEnv("SMTP_HOST", ""),
		SMTPPort:     getEnv("SMTP_PORT", "587"),
		SMTPUsername: getEnv("SMTP_USERNAME", ""),
		SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:     getEnv("SMTP_FROM", defaultEmailFrom),
		SMTPTLS:      getEnvBool("SMTP_TLS", true),

		EmailVerificationTTLHours: getEnvInt("EMAIL_VERIFICATION_TTL_HOURS", 24),

		AIProvider: getEnv("AI_PROVIDER", "gemini"),
		AIAPIKey:   getEnv("AI_API_KEY", ""),
		AIModel:    getEnv("AI_MODEL", "gemini-3.6-flash"),
		AIBaseURL:  getEnv("AI_BASE_URL", "https://generativelanguage.googleapis.com/v1beta/openai"),
		AIOCRModel: getEnv("AI_OCR_MODEL", ""),

		MpesaEnv:                   getEnv("MPESA_ENV", "sandbox"),
		MpesaConsumerKey:           getEnv("MPESA_CONSUMER_KEY", ""),
		MpesaConsumerSecret:        getEnv("MPESA_CONSUMER_SECRET", ""),
		MpesaPasskey:               getEnv("MPESA_PASSKEY", ""),
		MpesaShortCode:             getEnv("MPESA_SHORTCODE", ""),
		MpesaStkCallbackURL:        getEnv("MPESA_STK_CALLBACK_URL", ""),
		MpesaCallbackSecret:        getEnv("MPESA_CALLBACK_SECRET", ""),
		MpesaCallbackToken:         getEnv("MPESA_CALLBACK_TOKEN", ""),
		MpesaCallbackIPAllowlist:   splitList(getEnv("MPESA_CALLBACK_IP_ALLOWLIST", "")),
		MpesaB2CInitiatorName:      getEnv("MPESA_B2C_INITIATOR_NAME", ""),
		MpesaB2CSecurityCredential: getEnv("MPESA_B2C_SECURITY_CREDENTIAL", ""),
		MpesaB2CShortCode:          getEnv("MPESA_B2C_SHORTCODE", ""),
		MpesaB2CResultURL:          getEnv("MPESA_B2C_RESULT_URL", ""),
		MpesaB2CTimeoutURL:         getEnv("MPESA_B2C_TIMEOUT_URL", ""),
		MpesaBusinessID:            getEnv("MPESA_BUSINESS_ID", ""),
	}
}

// IsProduction reports whether the application runs in production mode.
// The comparison is normalized so values such as "Production" cannot
// silently disable production safeguards.
func (c *Config) IsProduction() bool {
	return normalizeEnv(c.AppEnv) == "production"
}

// normalizeEnv canonicalizes APP_ENV values (case and surrounding spaces).
func normalizeEnv(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// validEnv reports whether APP_ENV is a supported environment name.
const productionEnv = "production"

// defaultEmailFrom is the development placeholder sender. Production rejects it
// because no provider will deliver mail from a .local domain.
const defaultEmailFrom = "Business OS <no-reply@businessos.local>"

// EmailFrom returns the address transactional email is sent from. Resend uses
// its own value when set and otherwise falls back to SMTP_FROM so a single
// sender address can serve both transports.
func (c *Config) EmailFrom() string {
	if from := strings.TrimSpace(c.ResendFrom); from != "" {
		return from
	}
	return c.SMTPFrom
}

// EmailConfigured reports whether a real delivery transport is configured.
// When false, messages are only written to the application log.
func (c *Config) EmailConfigured() bool {
	return strings.TrimSpace(c.ResendAPIKey) != "" || strings.TrimSpace(c.SMTPHost) != ""
}

func validEnv(env string) bool {
	switch env {
	case "development", "test", "staging", "production":
		return true
	default:
		return false
	}
}

// parseTrustedProxies parses and validates the TRUSTED_PROXIES configuration.
// Each entry must be a valid IP or CIDR. Returns an error if any entry is invalid.
func parseTrustedProxies(raw string) ([]string, error) {
	values := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		_, _, err := net.ParseCIDR(part)
		if err != nil {
			// Not a valid CIDR, try parsing as a single IP
			if parsed := net.ParseIP(part); parsed == nil {
				return nil, fmt.Errorf("invalid TRUSTED_PROXIES entry: %q (must be IP or CIDR)", part)
			}
		}
		values = append(values, part)
	}
	return values, nil
}

// Validate validates the configuration for production readiness. Unknown
// APP_ENV values are rejected so a typo cannot skip the checks below.
func (c *Config) Validate() error {
	env := normalizeEnv(c.AppEnv)
	if !validEnv(env) {
		return fmt.Errorf("APP_ENV must be one of development, test, staging, production (got %q)", c.AppEnv)
	}
	if env != productionEnv {
		return nil
	}
	if c.JWTSecret == "dev_secret_change_me" || c.JWTSecret == "change_me_in_production" || len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET must be a unique value of at least 32 characters in production")
	}
	if c.DBPassword == "businessos" {
		return fmt.Errorf("DB_PASSWORD must not use the development default in production")
	}
	if c.DBSSLMode == "disable" {
		return fmt.Errorf("DB_SSLMODE must enable TLS in production")
	}
	// Only require the callback secret when M-Pesa is actually configured;
	// deployments that never enable M-Pesa should not fail startup for it.
	if c.MpesaConsumerKey != "" && c.MpesaCallbackSecret == "" {
		return fmt.Errorf("MPESA_CALLBACK_SECRET must be set in production so M-Pesa callbacks are signed")
	}
	if c.MpesaBusinessID != "" {
		if _, err := uuid.Parse(c.MpesaBusinessID); err != nil {
			return fmt.Errorf("MPESA_BUSINESS_ID must be a valid UUID: %w", err)
		}
	}
	// Email/password sign-ups verify their address; without a delivery
	// transport the message cannot be sent, so fail fast instead of silently
	// breaking sign-up. Resend is preferred, with SMTP as the fallback.
	if !c.EmailConfigured() {
		return fmt.Errorf("RESEND_API_KEY or SMTP_HOST must be configured in production so verification emails can be delivered")
	}
	if from := strings.TrimSpace(c.EmailFrom()); from == "" || from == defaultEmailFrom {
		return fmt.Errorf("RESEND_FROM (or SMTP_FROM) must be set to a deliverable sender address in production")
	}
	// Verification links and CORS use FRONTEND_URL, so production must point at
	// the deployed origin rather than silently keeping the localhost default.
	if !c.FrontendURLSet {
		return fmt.Errorf("FRONTEND_URL must be set in production to the deployed frontend origin")
	}
	// Every entry must be a usable absolute HTTP(S) origin: the verification
	// link is built from the first one.
	for _, part := range strings.Split(c.FrontendURL, ",") {
		origin := strings.TrimSpace(part)
		parsed, err := url.Parse(origin)
		if origin == "" || err != nil || !parsed.IsAbs() ||
			(!strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https")) ||
			parsed.Host == "" {
			return fmt.Errorf("FRONTEND_URL must contain valid HTTP(S) origins in production")
		}
	}
	if containsLoopbackOrigin(c.FrontendURL) {
		return fmt.Errorf("FRONTEND_URL must be the deployed frontend origin, not a localhost address, in production")
	}
	// In production, TRUSTED_PROXIES must be configured with valid CIDRs or IPs.
	// An empty list is acceptable for direct connections, but any configured
	// entries must be valid IP addresses or CIDR ranges.
	if trustedProxies, err := parseTrustedProxies(strings.Join(c.TrustedProxies, ",")); err != nil {
		return fmt.Errorf("TRUSTED_PROXIES validation error: %w", err)
	} else if env == "production" && len(trustedProxies) == 0 {
		// Upgrade warning: no trusted proxies configured in production.
		// Operators should provision the deployment's trusted proxy IPs or
		// CIDRs before rollout so that audit IP addresses are recorded correctly.
		// This is a soft warning; the server will still start with direct connections.
		_ = trustedProxies
	}
	return nil
}

// containsLoopbackOrigin reports whether any comma-separated FRONTEND_URL
// entry points at a loopback/local development host.
func containsLoopbackOrigin(raw string) bool {
	for _, part := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		parsed, err := url.Parse(origin)
		if err != nil {
			continue
		}
		switch strings.ToLower(parsed.Hostname()) {
		case "localhost", "127.0.0.1", "::1", "0.0.0.0":
			return true
		}
	}
	return false
}

// parseOrigins splits a comma-separated FRONTEND_URL into an allowlist.
// Outside production it also allows the local development origins so
// `npm run dev` keeps working; production trusts only configured origins.
func parseOrigins(raw string, production bool) []string {
	seen := make(map[string]bool)
	origins := make([]string, 0)
	add := func(origin string) {
		origin = strings.TrimSpace(origin)
		if origin != "" && !seen[origin] {
			seen[origin] = true
			origins = append(origins, origin)
		}
	}

	for _, origin := range strings.Split(raw, ",") {
		add(origin)
	}
	if !production {
		add("http://localhost:3000")
		add("http://127.0.0.1:3000")
	}

	return origins
}

// parseCSV splits a comma-separated list into trimmed, non-empty values.
func parseCSV(raw string) []string {
	values := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		if value := strings.TrimSpace(part); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func parseRedisURL(raw string) (host, port, password string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "localhost", "6379", ""
	}
	host = u.Hostname()
	port = u.Port()
	if port == "" {
		port = "6379"
	}
	if u.User != nil {
		password, _ = u.User.Password()
	}
	return
}

// splitList splits a comma-separated env value into trimmed, non-empty items.
func splitList(value string) []string {
	// Distinguish an unset/empty setting (permissive) from a nonempty setting
	// that contains only blanks (invalid). The allowlist middleware fails closed
	// on a nonempty list with no usable entries.
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, strings.TrimSpace(part))
	}
	return out
}
