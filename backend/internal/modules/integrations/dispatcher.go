package integrations

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/businessos/backend/internal/config"
	"gorm.io/gorm"
)

const (
	deliveryTimeout    = 10 * time.Second
	deliveryBatchSize  = 20
	maxResponseBodyLog = 2048
	maxErrorLog        = 500
	dispatcherInterval = 10 * time.Second
	webhookUserAgent   = "BusinessOS-Webhooks/1.0"
)

// retryBackoff is the delay before the next attempt after attempt 1, 2, ...
var retryBackoff = []time.Duration{
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
	6 * time.Hour,
}

// RetryDelay returns the backoff after the given attempt number.
func RetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	index := attempt - 1
	if index >= len(retryBackoff) {
		index = len(retryBackoff) - 1
	}
	return retryBackoff[index]
}

// Dispatcher claims due webhook deliveries and POSTs signed payloads with
// bounded retries. Claiming uses FOR UPDATE SKIP LOCKED so multiple API
// instances can run dispatchers without sending the same attempt twice.
type Dispatcher struct {
	repo        Repository
	client      *http.Client
	maxAttempts int
	now         func() time.Time
}

// NewDispatcher builds a dispatcher with a no-redirect HTTP client.
func NewDispatcher(repo Repository, maxAttempts int) *Dispatcher {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	return &Dispatcher{
		repo:        repo,
		maxAttempts: maxAttempts,
		now:         func() time.Time { return time.Now().UTC() },
		client: &http.Client{
			Timeout: deliveryTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// DispatchOnce claims and attempts one batch of due deliveries.
func (d *Dispatcher) DispatchOnce(ctx context.Context) (int, error) {
	claims, err := d.repo.ClaimDueDeliveries(d.now(), deliveryBatchSize, d.maxAttempts)
	if err != nil {
		return 0, err
	}
	attempted := 0
	var firstErr error
	for _, claim := range claims {
		if ctx.Err() != nil {
			if firstErr == nil {
				firstErr = ctx.Err()
			}
			break
		}
		attempted++
		outcome := d.attempt(ctx, claim)
		if err := d.repo.CompleteDelivery(outcome); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return attempted, firstErr
}

func (d *Dispatcher) attempt(ctx context.Context, claim ClaimedDelivery) DeliveryOutcome {
	started := d.now()
	statusCode, responseBody, sendErr := d.send(ctx, claim)
	duration := d.now().Sub(started)
	if duration < 0 {
		duration = 0
	}

	now := d.now()
	outcome := DeliveryOutcome{
		ID:             claim.ID,
		ResponseStatus: statusCode,
		ResponseBody:   truncate(responseBody, maxResponseBodyLog),
		DurationMS:     duration.Milliseconds(),
	}
	success := sendErr == nil && statusCode >= 200 && statusCode < 300
	if success {
		outcome.Status = DeliveryDelivered
		outcome.DeliveredAt = &now
		return outcome
	}
	if sendErr != nil {
		outcome.Error = truncate(sendErr.Error(), maxErrorLog)
	} else {
		outcome.Error = fmt.Sprintf("webhook endpoint returned HTTP %d", statusCode)
	}
	if claim.Attempt >= d.maxAttempts {
		outcome.Status = DeliveryFailed
		return outcome
	}
	outcome.Status = DeliveryRetrying
	next := now.Add(RetryDelay(claim.Attempt))
	outcome.NextAttemptAt = &next
	return outcome
}

func (d *Dispatcher) send(ctx context.Context, claim ClaimedDelivery) (int, string, error) {
	body := []byte(claim.Payload)
	timestamp := d.now().Unix()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, claim.URL, bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", webhookUserAgent)
	req.Header.Set(EventHeader, claim.EventType)
	req.Header.Set(DeliveryHeader, claim.ID.String())
	req.Header.Set(TimestampHeader, strconv.FormatInt(timestamp, 10))
	req.Header.Set(SignatureHeader, Sign(claim.Secret, timestamp, body))

	resp, err := d.client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyLog+1))
	if readErr != nil {
		return resp.StatusCode, string(data), readErr
	}
	return resp.StatusCode, string(data), nil
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

// StartDispatcher runs one dispatch pass immediately, then on a fixed tick
// until the returned stop function is called.
func StartDispatcher(db *gorm.DB, cfg *config.Config) func() {
	maxAttempts := 6
	if cfg != nil && cfg.WebhookMaxAttempts > 0 {
		maxAttempts = cfg.WebhookMaxAttempts
	}
	dispatcher := NewDispatcher(NewRepository(db), maxAttempts)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		dispatcher.run(ctx)
		ticker := time.NewTicker(dispatcherInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				dispatcher.run(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
	return cancel
}

func (d *Dispatcher) run(ctx context.Context) {
	attempted, err := d.DispatchOnce(ctx)
	if err != nil {
		log.Printf("integrations: webhook dispatch failed after %d attempt(s): %v", attempted, err)
		return
	}
	if attempted > 0 {
		log.Printf("integrations: attempted %d webhook delivery(ies)", attempted)
	}
}
