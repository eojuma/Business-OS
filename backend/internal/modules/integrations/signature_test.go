package integrations

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSignAndVerifySignature(t *testing.T) {
	secret := testSignatureSecret(t)
	body := []byte(`{"id":"123","type":"sale.created"}`)
	timestamp := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC).Unix()
	header := Sign(secret, timestamp, body)

	if !strings.HasPrefix(header, "t="+strconv.FormatInt(timestamp, 10)+",v1=") {
		t.Fatalf("signature header = %q, want timestamp and v1 parts", header)
	}
	now := time.Unix(timestamp, 0).Add(2 * time.Minute)
	if err := VerifySignature(secret, header, body, now, SignatureTolerance); err != nil {
		t.Fatalf("VerifySignature rejected valid signature: %v", err)
	}
}

func TestVerifySignatureRejectsTamperingAndWrongSecret(t *testing.T) {
	secret := testSignatureSecret(t)
	body := []byte(`{"amount":100}`)
	timestamp := time.Now().Unix()
	header := Sign(secret, timestamp, body)
	now := time.Unix(timestamp, 0)

	if err := VerifySignature(secret, header, []byte(`{"amount":10000}`), now, SignatureTolerance); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("tampered body error = %v, want ErrInvalidSignature", err)
	}
	if err := VerifySignature(testSignatureSecret(t), header, body, now, SignatureTolerance); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("wrong secret error = %v, want ErrInvalidSignature", err)
	}
	for _, malformed := range []string{
		"",
		"t=" + strconv.FormatInt(timestamp, 10),
		"v1=deadbeef",
		"t=notanumber,v1=deadbeef",
		"t=" + strconv.FormatInt(timestamp, 10) + ",v1=deadbeef",
		"t=" + strconv.FormatInt(timestamp, 10) + ",v1=",
	} {
		if err := VerifySignature(secret, malformed, body, now, SignatureTolerance); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("VerifySignature(%q) error = %v, want ErrInvalidSignature", malformed, err)
		}
	}
	if err := VerifySignature("", header, body, now, SignatureTolerance); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("empty secret error = %v, want ErrInvalidSignature", err)
	}
}

func TestVerifySignatureTolerance(t *testing.T) {
	secret := testSignatureSecret(t)
	body := []byte(`{"ok":true}`)
	signedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	header := Sign(secret, signedAt.Unix(), body)

	atEdge := signedAt.Add(SignatureTolerance)
	if err := VerifySignature(secret, header, body, atEdge, SignatureTolerance); err != nil {
		t.Fatalf("signature at tolerance edge rejected: %v", err)
	}
	tooOld := signedAt.Add(SignatureTolerance + time.Second)
	if err := VerifySignature(secret, header, body, tooOld, SignatureTolerance); !errors.Is(err, ErrSignatureExpired) {
		t.Fatalf("old signature error = %v, want ErrSignatureExpired", err)
	}
	tooFarFuture := signedAt.Add(-SignatureTolerance - time.Second)
	if err := VerifySignature(secret, header, body, tooFarFuture, SignatureTolerance); !errors.Is(err, ErrSignatureExpired) {
		t.Fatalf("future signature error = %v, want ErrSignatureExpired", err)
	}
	if err := VerifySignature(secret, header, body, tooOld, 0); err != nil {
		t.Fatalf("zero tolerance must skip timestamp check: %v", err)
	}
}

func TestVerifySignatureAcceptsRotatedSecretSignature(t *testing.T) {
	oldSecret := testSignatureSecret(t)
	newSecret := testSignatureSecret(t)
	body := []byte(`{"event":"payment.recorded"}`)
	timestamp := time.Now().Unix()
	now := time.Unix(timestamp, 0)
	oldSig := Sign(oldSecret, timestamp, body)
	newSig := Sign(newSecret, timestamp, body)
	header := strings.Replace(oldSig, "v1=", "v1=deadbeef,v1=", 1)
	if err := VerifySignature(newSecret, header, body, now, SignatureTolerance); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("invalid extra signature must not hide bad signature, got %v", err)
	}
	header = strings.Replace(oldSig, "v1=", "v1="+strings.TrimPrefix(newSig, "t="+strconv.FormatInt(timestamp, 10)+",v1=")+",v1=", 1)
	if err := VerifySignature(newSecret, header, body, now, SignatureTolerance); err != nil {
		t.Fatalf("VerifySignature rejected rotated signature pair: %v", err)
	}
	if err := VerifySignature(oldSecret, header, body, now, SignatureTolerance); err != nil {
		t.Fatalf("VerifySignature rejected old signature in pair: %v", err)
	}
}

func testSignatureSecret(t *testing.T) string {
	t.Helper()
	secret, err := generateWebhookSecret()
	if err != nil {
		t.Fatalf("generateWebhookSecret failed: %v", err)
	}
	return secret
}
