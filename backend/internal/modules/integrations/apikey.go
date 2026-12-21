package integrations

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Public API scopes. Each scope gates one or more read-only endpoints.
const (
	ScopeProductsRead  = "products:read"
	ScopeInventoryRead = "inventory:read"
	ScopeSalesRead     = "sales:read"
	ScopeCustomersRead = "customers:read"
	ScopeSuppliersRead = "suppliers:read"
	ScopeAnalyticsRead = "analytics:read"
)

// AllScopes lists every scope that can be granted to an API key.
var AllScopes = []string{
	ScopeProductsRead,
	ScopeInventoryRead,
	ScopeSalesRead,
	ScopeCustomersRead,
	ScopeSuppliersRead,
	ScopeAnalyticsRead,
}

const (
	apiKeyTokenPrefix  = "bos_"
	apiKeyPrefixBytes  = 4 // 8 hex characters
	apiKeySecretBytes  = 24
	webhookSecretBytes = 32
)

// ErrInvalidScope is returned when an API key request names an unknown scope.
var ErrInvalidScope = errors.New("invalid scope")

// IsValidScope reports whether scope is a grantable public API scope.
func IsValidScope(scope string) bool {
	for _, known := range AllScopes {
		if scope == known {
			return true
		}
	}
	return false
}

// NormalizeScopes trims, validates and deduplicates requested scopes while
// preserving their first-seen order.
func NormalizeScopes(scopes []string) (StringList, error) {
	if len(scopes) == 0 {
		return nil, fmt.Errorf("%w: at least one scope is required", ErrInvalidScope)
	}
	seen := make(map[string]bool, len(scopes))
	out := make(StringList, 0, len(scopes))
	for _, raw := range scopes {
		scope := strings.TrimSpace(raw)
		if !IsValidScope(scope) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidScope, scope)
		}
		if seen[scope] {
			continue
		}
		seen[scope] = true
		out = append(out, scope)
	}
	return out, nil
}

func generateAPIKey() (token, prefix, hash string, err error) {
	prefixBytes := make([]byte, apiKeyPrefixBytes)
	if _, err := rand.Read(prefixBytes); err != nil {
		return "", "", "", err
	}
	secretBytes := make([]byte, apiKeySecretBytes)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", "", "", err
	}
	prefix = hex.EncodeToString(prefixBytes)
	token = apiKeyTokenPrefix + prefix + "_" + base64.RawURLEncoding.EncodeToString(secretBytes)
	return token, prefix, hashAPIKeyToken(token), nil
}

func generateWebhookSecret() (string, error) {
	buf := make([]byte, webhookSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "whsec_" + base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashAPIKeyToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// parseAPIKeyPrefix extracts the lookup prefix from a presented API key.
// Malformed tokens are rejected before any database lookup.
func parseAPIKeyPrefix(token string) (string, bool) {
	if !strings.HasPrefix(token, apiKeyTokenPrefix) {
		return "", false
	}
	rest := strings.TrimPrefix(token, apiKeyTokenPrefix)
	parts := strings.SplitN(rest, "_", 2)
	if len(parts) != 2 || len(parts[0]) != apiKeyPrefixBytes*2 || len(parts[1]) < 16 {
		return "", false
	}
	return parts[0], true
}

// apiKeyHashMatches compares the stored token hash in constant time.
func apiKeyHashMatches(expectedHash, token string) bool {
	actual := hashAPIKeyToken(token)
	return subtle.ConstantTimeCompare([]byte(expectedHash), []byte(actual)) == 1
}
