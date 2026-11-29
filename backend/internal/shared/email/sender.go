package email

import (
	"log"
	"strings"

	"github.com/businessos/backend/internal/config"
)

// NewFromConfig builds the delivery transport from configuration. Resend is
// used when RESEND_API_KEY is set; otherwise SMTP is used when SMTP_HOST is
// set. With neither configured, messages are written to the application log for
// development.
func NewFromConfig(cfg *config.Config) Sender {
	if cfg == nil {
		return NewLog(nil)
	}
	if strings.TrimSpace(cfg.ResendAPIKey) != "" {
		from := cfg.EmailFrom()
		if strings.TrimSpace(cfg.ResendFrom) == "" {
			log.Printf("email: using Resend (from=%q; RESEND_FROM not set, falling back to SMTP_FROM)", from)
		} else {
			log.Printf("email: using Resend (from=%q)", from)
		}
		return NewResend(cfg.ResendAPIKey, from)
	}
	if strings.TrimSpace(cfg.SMTPHost) != "" {
		log.Printf("email: using SMTP (host=%q from=%q)", cfg.SMTPHost, cfg.SMTPFrom)
		return NewSMTP(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPFrom, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPTLS)
	}
	log.Printf("email: no delivery transport configured; messages will be logged")
	return NewLog(nil)
}
