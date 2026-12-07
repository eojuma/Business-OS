package email

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/resend/resend-go/v4"
)

const testRecipient = "person@example.com"

// newTestResendSender points a real Resend client at a local test server.
func newTestResendSender(t *testing.T, handler http.HandlerFunc) *ResendSender {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	base, err := url.Parse(server.URL + "/")
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}
	client := resend.NewCustomClient(server.Client(), "re_test_key")
	client.BaseURL = base

	return &ResendSender{
		Client: client,
		From:   "Business OS <no-reply@example.com>",
	}
}

func TestResendSenderSendsMessage(t *testing.T) {
	requests := make(chan resend.SendEmailRequest, 1)
	sender := newTestResendSender(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/emails" {
			t.Errorf("path = %s, want /emails", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer re_test_key" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer re_test_key")
		}
		var body resend.SendEmailRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		requests <- body

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resend.SendEmailResponse{Id: "email_123"})
	})

	err := sender.Send(context.Background(), Message{
		To:      "Person <" + testRecipient + ">",
		Subject: "Verify your email",
		Text:    "plain body",
		HTML:    "<p>html body</p>",
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	got := <-requests
	if got.From != "Business OS <no-reply@example.com>" {
		t.Fatalf("from = %q", got.From)
	}
	if len(got.To) != 1 || got.To[0] != testRecipient {
		t.Fatalf("to = %v, want [%s]", got.To, testRecipient)
	}
	if got.Subject != "Verify your email" {
		t.Fatalf("subject = %q", got.Subject)
	}
	if got.Text != "plain body" || got.Html != "<p>html body</p>" {
		t.Fatalf("body = text %q html %q", got.Text, got.Html)
	}
}

func TestResendSenderValidatesMessage(t *testing.T) {
	sender := &ResendSender{Client: resend.NewClient("re_test_key"), From: "no-reply@example.com"}

	tests := []struct {
		name string
		from string
		msg  Message
		want string
	}{
		{name: "missing from", from: "", msg: Message{To: testRecipient, Subject: "Hi", Text: "body"}, want: "from address"},
		{name: "missing recipient", from: "no-reply@example.com", msg: Message{Subject: "Hi", Text: "body"}, want: "missing recipient"},
		{name: "missing subject", from: "no-reply@example.com", msg: Message{To: testRecipient, Text: "body"}, want: "missing subject"},
		{name: "missing body", from: "no-reply@example.com", msg: Message{To: testRecipient, Subject: "Hi"}, want: "no body"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender.From = tt.from
			err := sender.Send(context.Background(), tt.msg)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Send error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestResendSenderReturnsAPIError(t *testing.T) {
	sender := newTestResendSender(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "invalid from address"})
	})

	err := sender.Send(context.Background(), Message{To: testRecipient, Subject: "Hi", Text: "body"})
	if err == nil {
		t.Fatal("Send succeeded, want an API error")
	}
	if !strings.Contains(err.Error(), "resend send") || !strings.Contains(err.Error(), "invalid from address") {
		t.Fatalf("Send error = %v", err)
	}
}
