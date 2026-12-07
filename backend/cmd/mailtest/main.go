// Command mailtest sends a single transactional email through the configured
// transport. It is a smoke test for RESEND_API_KEY/SMTP credentials and is not
// part of the API server.
//
// Usage:
//
//	go run ./cmd/mailtest you@example.com
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/shared/email"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: mailtest <recipient@example.com>")
	}

	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	sender := email.NewFromConfig(cfg)
	if _, ok := sender.(*email.LogSender); ok {
		log.Fatal("no email transport configured; set RESEND_API_KEY or SMTP_HOST")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err := sender.Send(ctx, email.Message{
		To:      os.Args[1],
		Subject: "Business OS email test",
		Text:    "Resend is working!",
		HTML:    "<p>Resend is working!</p>",
	})
	cancel()
	if err != nil {
		log.Fatalf("send test email: %v", err)
	}
	log.Print("test email sent")
}
