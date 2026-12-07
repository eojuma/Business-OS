package email

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/resend/resend-go/v4"
)

// defaultResendTimeout bounds a Resend API call when the caller does not
// provide a shorter deadline.
const defaultResendTimeout = 15 * time.Second

// ResendSender delivers messages through the Resend HTTP API.
//
// Resend is the preferred transport when RESEND_API_KEY is configured. The From
// address must belong to a domain verified in the Resend dashboard (or use
// onboarding@resend.dev for testing to the account owner's address).
type ResendSender struct {
	Client  *resend.Client
	From    string
	Timeout time.Duration
}

// NewResend builds a ResendSender.
func NewResend(apiKey, from string) *ResendSender {
	return &ResendSender{
		Client: resend.NewClient(apiKey),
		From:   from,
	}
}

// Send implements Sender.
func (s *ResendSender) Send(ctx context.Context, msg Message) error {
	if s.Client == nil {
		return fmt.Errorf("email: resend client is not configured")
	}
	from := sanitizeHeader(s.From)
	if from == "" {
		return fmt.Errorf("email: resend from address is not configured")
	}
	to := address(msg.To)
	if to == "" {
		return fmt.Errorf("email: missing recipient")
	}
	subject := sanitizeHeader(msg.Subject)
	if subject == "" {
		return fmt.Errorf("email: missing subject")
	}
	if strings.TrimSpace(msg.HTML) == "" && strings.TrimSpace(msg.Text) == "" {
		return fmt.Errorf("email: message has no body")
	}

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultResendTimeout
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	_, err := s.Client.Emails.SendWithContext(ctx, &resend.SendEmailRequest{
		From:    from,
		To:      []string{to},
		Subject: subject,
		Html:    msg.HTML,
		Text:    msg.Text,
	})
	if err != nil {
		return fmt.Errorf("email: resend send: %w", err)
	}
	return nil
}
