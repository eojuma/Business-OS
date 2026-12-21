package integrations

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Webhook request headers.
const (
	SignatureHeader = "X-BusinessOS-Signature"
	EventHeader     = "X-BusinessOS-Event"
	DeliveryHeader  = "X-BusinessOS-Delivery"
	TimestampHeader = "X-BusinessOS-Timestamp"
)

// SignatureTolerance bounds how old a signed webhook timestamp may be.
const SignatureTolerance = 5 * time.Minute

var (
	// ErrInvalidSignature means the signature header is malformed or does not
	// match the expected HMAC for the body and timestamp.
	ErrInvalidSignature = errors.New("invalid webhook signature")
	// ErrSignatureExpired means the signed timestamp is outside the tolerance.
	ErrSignatureExpired = errors.New("webhook signature timestamp is outside the tolerance")
)

func signatureHex(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// Sign returns the Signature header value for a webhook request body:
// "t=<unix timestamp>,v1=<hex HMAC-SHA256 of "<timestamp>.<body>">".
func Sign(secret string, timestamp int64, body []byte) string {
	return "t=" + strconv.FormatInt(timestamp, 10) + ",v1=" + signatureHex(secret, timestamp, body)
}

// VerifySignature checks a Signature header against the body. It accepts one
// or more v1 signatures so secrets can be rotated without dropping deliveries.
func VerifySignature(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	if header == "" || secret == "" {
		return ErrInvalidSignature
	}
	var timestampRaw string
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			timestampRaw = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	if timestampRaw == "" || len(signatures) == 0 {
		return ErrInvalidSignature
	}
	timestamp, err := strconv.ParseInt(timestampRaw, 10, 64)
	if err != nil {
		return ErrInvalidSignature
	}
	expected := signatureHex(secret, timestamp, body)
	matched := false
	for _, candidate := range signatures {
		if hmac.Equal([]byte(strings.ToLower(candidate)), []byte(expected)) {
			matched = true
		}
	}
	if !matched {
		return ErrInvalidSignature
	}
	if tolerance > 0 {
		delta := now.Sub(time.Unix(timestamp, 0))
		if delta < 0 {
			delta = -delta
		}
		if delta > tolerance {
			return ErrSignatureExpired
		}
	}
	return nil
}
