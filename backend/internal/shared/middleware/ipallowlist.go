package middleware

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
)

// RequireIPAllowlist restricts a route to the configured IPs/CIDRs. An empty
// allowlist disables the check so deployments that have not configured it keep
// working; the callback token and HMAC still apply. A nonempty allowlist that
// contains an invalid entry, or only blank entries, fails closed instead of
// silently becoming unrestricted.
func RequireIPAllowlist(entries []string) gin.HandlerFunc {
	prefixes, parseErr := parsePrefixes(entries)
	return func(c *gin.Context) {
		if parseErr != nil {
			response.Error(c, 403, "callback source not allowed")
			c.Abort()
			return
		}
		if len(prefixes) == 0 {
			c.Next()
			return
		}
		addr, err := netip.ParseAddr(c.ClientIP())
		if err != nil {
			response.Error(c, 403, "callback source not allowed")
			c.Abort()
			return
		}
		unmapped := addr.Unmap()
		for _, prefix := range prefixes {
			// Match IPv4 prefixes against the unmapped form. For IPv6 prefixes,
			// also check the mapped form: a proxy may have reported an IPv4
			// client in IPv4-mapped IPv6 form, but Gin normalizes ClientIP to
			// dotted-quad, so the original form is no longer available.
			if prefix.Contains(addr) || prefix.Contains(unmapped) {
				c.Next()
				return
			}
			if unmapped.Is4() && prefix.Contains(netip.AddrFrom16(unmapped.As16())) {
				c.Next()
				return
			}
		}
		response.Error(c, 403, "callback source not allowed")
		c.Abort()
	}
}

func parsePrefixes(entries []string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(entries))
	nonBlank := 0
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		nonBlank++
		if !strings.Contains(entry, "/") {
			if addr, err := netip.ParseAddr(entry); err == nil {
				prefix, normErr := normalizePrefix(netip.PrefixFrom(addr, addr.BitLen()))
				if normErr != nil {
					return nil, normErr
				}
				prefixes = append(prefixes, prefix)
				continue
			}
			return nil, fmt.Errorf("invalid IP allowlist entry %q", entry)
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid IP allowlist entry %q: %w", entry, err)
		}
		normalized, normErr := normalizePrefix(prefix)
		if normErr != nil {
			return nil, normErr
		}
		prefixes = append(prefixes, normalized)
	}
	// A nonempty configuration that yields no addresses must not disable the
	// restriction; only an explicitly empty configuration is permissive.
	if len(entries) > 0 && nonBlank == 0 {
		return nil, fmt.Errorf("IP allowlist contains no addresses")
	}
	return prefixes, nil
}

// normalizePrefix converts an IPv4-mapped IPv6 prefix to its IPv4 equivalent so
// it can match an unmapped client address (and vice versa).
//
// An IPv4-mapped prefix shorter than /96 has no IPv4 equivalent: rebasing it
// would widen it to a range the operator did not configure (a mapped /95 would
// become IPv4 /0 and allow every IPv4 source). Such entries are rejected rather
// than clamped.
func normalizePrefix(prefix netip.Prefix) (netip.Prefix, error) {
	addr := prefix.Addr()
	if !addr.Is4In6() {
		return prefix, nil
	}
	if prefix.Bits() < 96 {
		return netip.Prefix{}, fmt.Errorf(
			"invalid IP allowlist entry %q: IPv4-mapped prefix must be at least /96", prefix)
	}
	return netip.PrefixFrom(addr.Unmap(), prefix.Bits()-96), nil
}
