package email

import (
	"testing"

	"github.com/businessos/backend/internal/config"
)

func TestNewFromConfigPrefersResend(t *testing.T) {
	sender := NewFromConfig(&config.Config{
		ResendAPIKey: "re_test_key",
		ResendFrom:   "Business OS <no-reply@example.com>",
		SMTPHost:     "smtp.example.com",
	})
	if _, ok := sender.(*ResendSender); !ok {
		t.Fatalf("sender = %T, want *ResendSender", sender)
	}
}

func TestNewFromConfigFallsBackToSMTP(t *testing.T) {
	sender := NewFromConfig(&config.Config{
		SMTPHost: "smtp.example.com",
		SMTPFrom: "Business OS <no-reply@example.com>",
	})
	if _, ok := sender.(*SMTPSender); !ok {
		t.Fatalf("sender = %T, want *SMTPSender", sender)
	}
}

func TestNewFromConfigFallsBackToLog(t *testing.T) {
	sender := NewFromConfig(&config.Config{})
	if _, ok := sender.(*LogSender); !ok {
		t.Fatalf("sender = %T, want *LogSender", sender)
	}
}
