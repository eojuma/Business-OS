package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/modules/business"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/events"
	sharedmw "github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func setupIntegrationsTestDB(t *testing.T) (*gorm.DB, uuid.UUID) {
	t.Helper()

	testDBURL := os.Getenv("TEST_DATABASE_URL")
	if testDBURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}
	parsedURL, err := url.Parse(testDBURL)
	if err != nil || parsedURL.Hostname() == "" || parsedURL.User == nil {
		t.Fatalf("invalid TEST_DATABASE_URL: %v", err)
	}
	if dbName := strings.TrimPrefix(parsedURL.Path, "/"); dbName == "" {
		t.Fatal("invalid TEST_DATABASE_URL: database name is required")
	}

	db := database.NewPostgresFromURL(testDBURL)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		t.Fatalf("database not reachable: %v", err)
	}

	schemaName := fmt.Sprintf("test_integrations_%s", uuid.New().String()[:8])
	if err := db.Exec(fmt.Sprintf("CREATE SCHEMA %s", schemaName)).Error; err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	db = db.Session(&gorm.Session{NewDB: true})
	if err := db.Exec(fmt.Sprintf("SET search_path TO %s", schemaName)).Error; err != nil {
		t.Fatalf("set search_path: %v", err)
	}
	if err := migrations.Up(db); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	testBusiness := business.Business{ID: uuid.New(), Name: "Integrations Test Business"}
	if err := db.Create(&testBusiness).Error; err != nil {
		t.Fatalf("create business: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Exec(fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE", schemaName)).Error; err != nil {
			t.Logf("cleanup warning: %v", err)
		}
	})
	return db, testBusiness.ID
}

func testConfig() *config.Config {
	return &config.Config{AppEnv: "test"}
}

func TestAPIKeyLifecycleIntegration(t *testing.T) {
	db, businessID := setupIntegrationsTestDB(t)
	svc := &service{repo: NewRepository(db), now: func() time.Time { return time.Now().UTC() }}
	now := time.Now().UTC()

	key, token, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{
		Name:   "  Point of sale  ",
		Scopes: []string{ScopeSalesRead, ScopeProductsRead, ScopeSalesRead},
	})
	if err != nil {
		t.Fatalf("CreateAPIKey failed: %v", err)
	}
	if key.Name != "Point of sale" {
		t.Fatalf("name = %q, want trimmed", key.Name)
	}
	if key.KeyHash == "" || strings.Contains(token, key.KeyHash) {
		t.Fatalf("key hash = %q, token = %q", key.KeyHash, token)
	}
	prefix, ok := parseAPIKeyPrefix(token)
	if !ok || prefix != key.Prefix {
		t.Fatalf("token prefix = (%q, %t), key prefix = %q", prefix, ok, key.Prefix)
	}
	if len(key.Scopes) != 2 || key.Scopes[0] != ScopeSalesRead || key.Scopes[1] != ScopeProductsRead {
		t.Fatalf("scopes = %v, want deduplicated requested order", key.Scopes)
	}

	var stored APIKey
	if err := db.First(&stored, "id = ?", key.ID).Error; err != nil {
		t.Fatalf("load stored key: %v", err)
	}
	if stored.KeyHash != hashAPIKeyToken(token) {
		t.Fatalf("stored hash = %q, want token SHA-256", stored.KeyHash)
	}
	if stored.LastUsedAt != nil {
		t.Fatalf("new key last_used_at = %v, want nil", stored.LastUsedAt)
	}

	list, err := svc.ListAPIKeys(businessID)
	if err != nil || len(list) != 1 || list[0].ID != key.ID {
		t.Fatalf("ListAPIKeys = (%v, %v), want key %v", list, err, key.ID)
	}

	authenticated, err := svc.AuthenticateAPIKey(token)
	if err != nil {
		t.Fatalf("AuthenticateAPIKey failed: %v", err)
	}
	if authenticated.ID != key.ID || authenticated.BusinessID != businessID || authenticated.LastUsedAt == nil {
		t.Fatalf("authenticated key = %+v", authenticated)
	}
	if err := db.First(&stored, "id = ?", key.ID).Error; err != nil || stored.LastUsedAt == nil {
		t.Fatalf("last_used_at not persisted: %v", err)
	}
	mutated := []byte(token)
	if mutated[len(mutated)-1] == 'A' {
		mutated[len(mutated)-1] = 'B'
	} else {
		mutated[len(mutated)-1] = 'A'
	}
	if _, err := svc.AuthenticateAPIKey(string(mutated)); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("wrong secret error = %v, want ErrInvalidAPIKey", err)
	}
	if _, err := svc.AuthenticateAPIKey("not-a-key"); !errors.Is(err, ErrInvalidAPIKey) {
		t.Fatalf("malformed token error = %v, want ErrInvalidAPIKey", err)
	}

	rotated, rotatedToken, err := svc.RotateAPIKey(key.ID, businessID)
	if err != nil {
		t.Fatalf("RotateAPIKey failed: %v", err)
	}
	if rotated.ID == key.ID || rotatedToken == token {
		t.Fatalf("rotation did not create a distinct key/token: %+v", rotated)
	}
	if rotated.Name != key.Name || len(rotated.Scopes) != len(key.Scopes) {
		t.Fatalf("rotated metadata = %+v, want same name and scopes", rotated)
	}
	if _, err := svc.AuthenticateAPIKey(token); !errors.Is(err, ErrAPIKeyRevoked) {
		t.Fatalf("old token error = %v, want ErrAPIKeyRevoked", err)
	}
	if _, err := svc.AuthenticateAPIKey(rotatedToken); err != nil {
		t.Fatalf("rotated token rejected: %v", err)
	}
	if _, _, err := svc.RotateAPIKey(key.ID, businessID); !errors.Is(err, ErrAPIKeyRevoked) {
		t.Fatalf("rotate revoked key error = %v, want ErrAPIKeyRevoked", err)
	}

	otherBusiness := business.Business{ID: uuid.New(), Name: "Other"}
	if err := db.Create(&otherBusiness).Error; err != nil {
		t.Fatalf("create other business: %v", err)
	}
	if _, _, err := svc.RotateAPIKey(rotated.ID, otherBusiness.ID); !errors.Is(err, ErrAPIKeyNotFound) {
		t.Fatalf("cross-business rotate error = %v, want ErrAPIKeyNotFound", err)
	}
	if keys, err := svc.ListAPIKeys(otherBusiness.ID); err != nil || len(keys) != 0 {
		t.Fatalf("other business keys = (%v, %v), want empty", keys, err)
	}

	if err := svc.RevokeAPIKey(rotated.ID, businessID); err != nil {
		t.Fatalf("RevokeAPIKey failed: %v", err)
	}
	if _, err := svc.AuthenticateAPIKey(rotatedToken); !errors.Is(err, ErrAPIKeyRevoked) {
		t.Fatalf("revoked token error = %v, want ErrAPIKeyRevoked", err)
	}
	if err := svc.RevokeAPIKey(rotated.ID, businessID); err != nil {
		t.Fatalf("idempotent revoke failed: %v", err)
	}
	if err := svc.RevokeAPIKey(uuid.New(), businessID); !errors.Is(err, ErrAPIKeyNotFound) {
		t.Fatalf("revoke unknown error = %v, want ErrAPIKeyNotFound", err)
	}

	if _, _, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{Name: "", Scopes: []string{ScopeSalesRead}}); !errors.Is(err, ErrInvalidAPIKeyName) {
		t.Fatalf("empty name error = %v, want ErrInvalidAPIKeyName", err)
	}
	if _, _, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{Name: "bad", Scopes: []string{"admin:all"}}); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("bad scope error = %v, want ErrInvalidScope", err)
	}
	past := now.Add(-time.Minute)
	if _, _, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{Name: "past", Scopes: []string{ScopeSalesRead}, ExpiresAt: &past}); !errors.Is(err, ErrInvalidAPIKeyExpiry) {
		t.Fatalf("past expiry error = %v, want ErrInvalidAPIKeyExpiry", err)
	}

	future := now.Add(time.Hour)
	expiring, expiringToken, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{
		Name: "expiring", Scopes: []string{ScopeSalesRead}, ExpiresAt: &future,
	})
	if err != nil {
		t.Fatalf("create expiring key: %v", err)
	}
	svc.now = func() time.Time { return future.Add(time.Second) }
	if _, err := svc.AuthenticateAPIKey(expiringToken); !errors.Is(err, ErrAPIKeyExpired) {
		t.Fatalf("expired token error = %v, want ErrAPIKeyExpired", err)
	}
	replacement, replacementToken, err := svc.RotateAPIKey(expiring.ID, businessID)
	if err != nil {
		t.Fatalf("rotate expired key failed: %v", err)
	}
	if replacement.ExpiresAt != nil {
		t.Fatalf("rotated expired key expiry = %v, want nil", replacement.ExpiresAt)
	}
	if _, err := svc.AuthenticateAPIKey(replacementToken); err != nil {
		t.Fatalf("replacement token rejected: %v", err)
	}
}

func TestSubscriptionLifecycleAndPublishIntegration(t *testing.T) {
	db, businessID := setupIntegrationsTestDB(t)
	svc := NewService(NewRepository(db), testConfig())

	sub, secret, err := svc.CreateSubscription(businessID, nil, SubscriptionInput{
		URL:    "https://hooks.example.test/businessos",
		Events: []string{events.TypeSaleCreated, events.TypePaymentRecorded, events.TypeSaleCreated},
	})
	if err != nil {
		t.Fatalf("CreateSubscription failed: %v", err)
	}
	if !strings.HasPrefix(secret, "whsec_") || sub.Secret != secret {
		t.Fatalf("secret = %q / %q, want whsec_ secret", secret, sub.Secret)
	}
	if !sub.Active {
		t.Fatal("default subscription must be active")
	}
	if len(sub.Events) != 2 || sub.Events[0] != events.TypeSaleCreated || sub.Events[1] != events.TypePaymentRecorded {
		t.Fatalf("events = %v", sub.Events)
	}

	inactive := false
	inactiveSub, _, err := svc.CreateSubscription(businessID, nil, SubscriptionInput{
		URL: "http://localhost:9000/hook", Events: []string{events.TypeStockLow}, Active: &inactive,
	})
	if err != nil {
		t.Fatalf("create inactive subscription: %v", err)
	}
	var stored WebhookSubscription
	if err := db.First(&stored, "id = ?", inactiveSub.ID).Error; err != nil {
		t.Fatalf("load inactive subscription: %v", err)
	}
	if stored.Active {
		t.Fatal("inactive subscription was persisted as active")
	}

	credentialURL := (&url.URL{Scheme: "https", User: url.UserPassword("user", "pass"), Host: "example.test", Path: "/hook"}).String()
	for _, bad := range []SubscriptionInput{
		{URL: "ftp://example.test/hook", Events: []string{events.TypeSaleCreated}},
		{URL: "/relative", Events: []string{events.TypeSaleCreated}},
		{URL: credentialURL, Events: []string{events.TypeSaleCreated}},
		{URL: "https://hooks.example.test", Events: nil},
		{URL: "https://hooks.example.test", Events: []string{"unknown.event"}},
	} {
		if _, _, err := svc.CreateSubscription(businessID, nil, bad); !errors.Is(err, ErrInvalidWebhookURL) && !errors.Is(err, ErrInvalidWebhookEvents) {
			t.Fatalf("CreateSubscription(%+v) error = %v, want URL/event validation error", bad, err)
		}
	}

	list, err := svc.ListSubscriptions(businessID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListSubscriptions = (%v, %v), want 2", list, err)
	}

	newURL := " https://hooks.example.test/updated "
	newEvents := []string{events.TypeStockLow}
	active := true
	updated, err := svc.UpdateSubscription(sub.ID, businessID, SubscriptionUpdate{
		URL: &newURL, Events: newEvents, Active: &active,
	})
	if err != nil {
		t.Fatalf("UpdateSubscription failed: %v", err)
	}
	if updated.URL != "https://hooks.example.test/updated" || len(updated.Events) != 1 || updated.Events[0] != events.TypeStockLow || !updated.Active {
		t.Fatalf("updated subscription = %+v", updated)
	}
	if _, err := svc.UpdateSubscription(sub.ID, businessID, SubscriptionUpdate{URL: stringPtr("ftp://bad")}); !errors.Is(err, ErrInvalidWebhookURL) {
		t.Fatalf("invalid update URL error = %v, want ErrInvalidWebhookURL", err)
	}

	rotated, newSecret, err := svc.RotateSubscriptionSecret(sub.ID, businessID)
	if err != nil {
		t.Fatalf("RotateSubscriptionSecret failed: %v", err)
	}
	if newSecret == secret || rotated.Secret != newSecret || !strings.HasPrefix(newSecret, "whsec_") {
		t.Fatalf("rotated secret = %q, sub secret = %q", newSecret, rotated.Secret)
	}
	var storedSecret WebhookSubscription
	if err := db.First(&storedSecret, "id = ?", sub.ID).Error; err != nil || storedSecret.Secret != newSecret {
		t.Fatalf("persisted secret = %q, err = %v", storedSecret.Secret, err)
	}

	// Publish creates deliveries only for active matching subscriptions.
	if err := svc.Publish(events.Event{
		BusinessID: businessID,
		Type:       events.TypeSaleCreated,
		Data:       map[string]any{"sale_id": uuid.New()},
	}); err != nil {
		t.Fatalf("Publish sale.created failed: %v", err)
	}
	var deliveries []WebhookDelivery
	if err := db.Where("business_id = ? AND event_type = ?", businessID, events.TypeSaleCreated).Find(&deliveries).Error; err != nil {
		t.Fatalf("load deliveries: %v", err)
	}
	// Both subscriptions now listen to stock.low, not sale.created: no sale delivery.
	if len(deliveries) != 0 {
		t.Fatalf("sale.created deliveries = %d, want 0 after event updates", len(deliveries))
	}

	if err := svc.Publish(events.Event{
		BusinessID: businessID,
		Type:       events.TypeStockLow,
		Data:       map[string]any{"product_id": uuid.New(), "quantity": int64(0)},
	}); err != nil {
		t.Fatalf("Publish stock.low failed: %v", err)
	}
	if err := db.Where("business_id = ? AND event_type = ?", businessID, events.TypeStockLow).Find(&deliveries).Error; err != nil {
		t.Fatalf("load stock deliveries: %v", err)
	}
	// active main subscription + inactive subscription must be skipped.
	if len(deliveries) != 1 {
		t.Fatalf("stock.low deliveries = %d, want 1", len(deliveries))
	}
	delivery := deliveries[0]
	if delivery.SubscriptionID != sub.ID || delivery.Status != DeliveryPending || delivery.Attempt != 0 {
		t.Fatalf("delivery = %+v", delivery)
	}
	var payload struct {
		ID        uuid.UUID      `json:"id"`
		Type      string         `json:"type"`
		CreatedAt time.Time      `json:"created_at"`
		Data      map[string]any `json:"data"`
	}
	if err := json.Unmarshal(delivery.Payload, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.ID != delivery.ID || payload.Type != events.TypeStockLow || payload.CreatedAt.IsZero() || payload.Data["quantity"] != float64(0) {
		t.Fatalf("payload = %+v", payload)
	}

	if err := svc.Publish(events.Event{BusinessID: businessID, Type: "unknown.event"}); !errors.Is(err, ErrInvalidWebhookEvents) {
		t.Fatalf("invalid event error = %v, want ErrInvalidWebhookEvents", err)
	}
	if err := svc.Publish(events.Event{BusinessID: uuid.New(), Type: events.TypeStockLow}); err != nil {
		t.Fatalf("publish for business without subscriptions failed: %v", err)
	}

	// Delivery logs paginate and retry rejects non-failed deliveries.
	if logs, total, err := svc.ListDeliveries(businessID, sub.ID, 1, 10); err != nil || len(logs) != 1 || total != 1 {
		t.Fatalf("ListDeliveries = (%v, %v, %v), want 1 delivery", logs, total, err)
	}
	if _, _, err := svc.ListDeliveries(businessID, uuid.New(), 1, 10); !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("missing subscription logs error = %v, want ErrSubscriptionNotFound", err)
	}
	if _, err := svc.RetryDelivery(delivery.ID, businessID); !errors.Is(err, ErrDeliveryNotRetryable) {
		t.Fatalf("retry pending error = %v, want ErrDeliveryNotRetryable", err)
	}
	if _, err := svc.RetryDelivery(uuid.New(), businessID); !errors.Is(err, ErrDeliveryNotFound) {
		t.Fatalf("retry missing error = %v, want ErrDeliveryNotFound", err)
	}
	if _, err := svc.RetryDelivery(delivery.ID, uuid.New()); !errors.Is(err, ErrDeliveryNotFound) {
		t.Fatalf("cross-business retry error = %v, want ErrDeliveryNotFound", err)
	}

	if err := svc.DeleteSubscription(inactiveSub.ID, businessID); err != nil {
		t.Fatalf("DeleteSubscription failed: %v", err)
	}
	if err := svc.DeleteSubscription(inactiveSub.ID, businessID); !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("delete missing error = %v, want ErrSubscriptionNotFound", err)
	}
}

func TestProductionSubscriptionRequiresHTTPS(t *testing.T) {
	db, businessID := setupIntegrationsTestDB(t)
	svc := NewService(NewRepository(db), &config.Config{AppEnv: "production"})
	if _, _, err := svc.CreateSubscription(businessID, nil, SubscriptionInput{
		URL: "http://hooks.example.test/", Events: []string{events.TypeSaleCreated},
	}); !errors.Is(err, ErrInvalidWebhookURL) {
		t.Fatalf("production http subscription error = %v, want ErrInvalidWebhookURL", err)
	}
	if _, _, err := svc.CreateSubscription(businessID, nil, SubscriptionInput{
		URL: "https://127.0.0.1/hook", Events: []string{events.TypeSaleCreated},
	}); !errors.Is(err, ErrInvalidWebhookURL) {
		t.Fatalf("production loopback subscription error = %v, want ErrInvalidWebhookURL", err)
	}
	if _, _, err := svc.CreateSubscription(businessID, nil, SubscriptionInput{
		URL: "https://hooks.example.test/hook", Events: []string{events.TypeSaleCreated},
	}); err != nil {
		t.Fatalf("production public https subscription failed: %v", err)
	}
}

func TestDispatcherRetriesAndSignsDeliveriesIntegration(t *testing.T) {
	db, businessID := setupIntegrationsTestDB(t)
	svcImpl := &service{repo: NewRepository(db), now: func() time.Time { return time.Now().UTC() }}
	baseTime := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	now := baseTime
	clock := func() time.Time { return now }
	svcImpl.now = clock

	var mu sync.Mutex
	var requests []recordedWebhookRequest
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		requests = append(requests, recordedWebhookRequest{
			Method:      r.Method,
			Headers:     r.Header.Clone(),
			Body:        body,
			ContentType: r.Header.Get("Content-Type"),
		})
		mu.Unlock()
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("upstream failed"))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	sub, secret, err := svcImpl.CreateSubscription(businessID, nil, SubscriptionInput{
		URL: server.URL + "/hook", Events: []string{events.TypeSaleCreated},
	})
	if err != nil {
		t.Fatalf("CreateSubscription failed: %v", err)
	}
	if err := svcImpl.Publish(events.Event{
		BusinessID: businessID,
		Type:       events.TypeSaleCreated,
		Data:       map[string]any{"sale_id": uuid.New(), "total_amount": int64(4200)},
	}); err != nil {
		t.Fatalf("Publish failed: %v", err)
	}
	deliveries, _, err := svcImpl.ListDeliveries(businessID, sub.ID, 1, 10)
	if err != nil || len(deliveries) != 1 {
		t.Fatalf("ListDeliveries = (%v, %v), want 1", deliveries, err)
	}
	deliveryID := deliveries[0].ID
	repo := NewRepository(db)
	dispatcher := NewDispatcher(repo, 3)
	dispatcher.now = clock

	// Attempt 1 fails with 500 and schedules retry in 30s.
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 1 {
		t.Fatalf("first DispatchOnce = (%d, %v), want (1, nil)", attempted, err)
	}
	assertDeliveryState(t, repo, deliveryID, businessID, DeliveryRetrying, 1, http.StatusInternalServerError, "HTTP 500", baseTime.Add(30*time.Second))

	// Not due yet.
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 0 {
		t.Fatalf("early DispatchOnce = (%d, %v), want (0, nil)", attempted, err)
	}

	// Attempt 2 at +30s fails and schedules retry in 2m.
	now = baseTime.Add(30 * time.Second)
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 1 {
		t.Fatalf("second DispatchOnce = (%d, %v), want (1, nil)", attempted, err)
	}
	assertDeliveryState(t, repo, deliveryID, businessID, DeliveryRetrying, 2, http.StatusInternalServerError, "HTTP 500", now.Add(2*time.Minute))

	// Attempt 3 at +2m succeeds.
	now = now.Add(2 * time.Minute)
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 1 {
		t.Fatalf("third DispatchOnce = (%d, %v), want (1, nil)", attempted, err)
	}
	delivered, err := repo.FindDelivery(deliveryID, businessID)
	if err != nil {
		t.Fatalf("FindDelivery failed: %v", err)
	}
	if delivered.Status != DeliveryDelivered || delivered.Attempt != 3 || delivered.ResponseStatus != http.StatusNoContent ||
		delivered.ResponseBody != "" || delivered.Error != "" || delivered.DeliveredAt == nil {
		t.Fatalf("delivered record = %+v", delivered)
	}
	if !delivered.DeliveredAt.Equal(now) {
		t.Fatalf("delivered_at = %v, want %v", delivered.DeliveredAt, now)
	}
	// Delivered rows are never claimed again.
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 0 {
		t.Fatalf("post-delivery DispatchOnce = (%d, %v), want (0, nil)", attempted, err)
	}

	mu.Lock()
	captured := append([]recordedWebhookRequest(nil), requests...)
	mu.Unlock()
	if len(captured) != 3 {
		t.Fatalf("requests = %d, want 3", len(captured))
	}
	for i, req := range captured {
		if req.Method != http.MethodPost {
			t.Fatalf("request %d method = %s, want POST", i+1, req.Method)
		}
		if req.ContentType != "application/json" {
			t.Fatalf("request %d content-type = %q, want application/json", i+1, req.ContentType)
		}
		if req.Headers.Get(EventHeader) != events.TypeSaleCreated {
			t.Fatalf("request %d event = %q", i+1, req.Headers.Get(EventHeader))
		}
		if req.Headers.Get(DeliveryHeader) != deliveryID.String() {
			t.Fatalf("request %d delivery = %q, want %q", i+1, req.Headers.Get(DeliveryHeader), deliveryID)
		}
		timestamp, err := strconv.ParseInt(req.Headers.Get(TimestampHeader), 10, 64)
		if err != nil {
			t.Fatalf("request %d timestamp header invalid: %q", i+1, req.Headers.Get(TimestampHeader))
		}
		if err := VerifySignature(secret, req.Headers.Get(SignatureHeader), req.Body, time.Unix(timestamp, 0), SignatureTolerance); err != nil {
			t.Fatalf("request %d signature did not verify: %v", i+1, err)
		}
		var payload struct {
			ID   uuid.UUID `json:"id"`
			Type string    `json:"type"`
			Data struct {
				TotalAmount int64 `json:"total_amount"`
			} `json:"data"`
		}
		if err := json.Unmarshal(req.Body, &payload); err != nil {
			t.Fatalf("request %d payload decode: %v", i+1, err)
		}
		if payload.ID != deliveryID || payload.Type != events.TypeSaleCreated || payload.Data.TotalAmount != 4200 {
			t.Fatalf("request %d payload = %+v", i+1, payload)
		}
	}
}

func TestDispatcherFailsAfterMaxAttemptsAndManualRetryIntegration(t *testing.T) {
	db, businessID := setupIntegrationsTestDB(t)
	baseTime := time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC)
	now := baseTime
	svcImpl := &service{repo: NewRepository(db), now: func() time.Time { return now }}

	var succeed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if succeed.Load() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("downstream down"))
	}))
	defer server.Close()

	sub, _, err := svcImpl.CreateSubscription(businessID, nil, SubscriptionInput{
		URL: server.URL, Events: []string{events.TypePaymentRecorded},
	})
	if err != nil {
		t.Fatalf("CreateSubscription failed: %v", err)
	}
	if err := svcImpl.Publish(events.Event{
		BusinessID: businessID,
		Type:       events.TypePaymentRecorded,
		Data:       map[string]any{"amount": int64(1000)},
	}); err != nil {
		t.Fatalf("Publish failed: %v", err)
	}
	deliveries, _, err := svcImpl.ListDeliveries(businessID, sub.ID, 1, 10)
	if err != nil || len(deliveries) != 1 {
		t.Fatalf("ListDeliveries = (%v, %v)", deliveries, err)
	}
	deliveryID := deliveries[0].ID
	repo := NewRepository(db)
	dispatcher := NewDispatcher(repo, 2)
	dispatcher.now = func() time.Time { return now }

	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 1 {
		t.Fatalf("first DispatchOnce = (%d, %v)", attempted, err)
	}
	now = baseTime.Add(30 * time.Second)
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 1 {
		t.Fatalf("second DispatchOnce = (%d, %v)", attempted, err)
	}
	failed, err := repo.FindDelivery(deliveryID, businessID)
	if err != nil {
		t.Fatalf("FindDelivery failed: %v", err)
	}
	if failed.Status != DeliveryFailed || failed.Attempt != 2 || failed.ResponseStatus != http.StatusBadGateway ||
		failed.Error != "webhook endpoint returned HTTP 502" || failed.ResponseBody != "downstream down" {
		t.Fatalf("failed record = %+v", failed)
	}
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 0 {
		t.Fatalf("DispatchOnce on failed delivery = (%d, %v), want (0, nil)", attempted, err)
	}

	// Manual retry resets the delivery and makes it immediately claimable.
	retried, err := svcImpl.RetryDelivery(deliveryID, businessID)
	if err != nil {
		t.Fatalf("RetryDelivery failed: %v", err)
	}
	if retried.Status != DeliveryPending || retried.Attempt != 0 || retried.Error != "" || retried.ResponseStatus != 0 ||
		retried.ResponseBody != "" || retried.DurationMS != 0 || !retried.NextAttemptAt.Equal(now) {
		t.Fatalf("retried record = %+v", retried)
	}
	stored, err := repo.FindDelivery(deliveryID, businessID)
	if err != nil || stored.Status != DeliveryPending || stored.Attempt != 0 || stored.Error != "" ||
		stored.ResponseStatus != 0 || stored.ResponseBody != "" {
		t.Fatalf("stored after retry = %+v, err=%v", stored, err)
	}

	succeed.Store(true)
	if attempted, err := dispatcher.DispatchOnce(context.Background()); err != nil || attempted != 1 {
		t.Fatalf("retry DispatchOnce = (%d, %v), want (1, nil)", attempted, err)
	}
	stored, err = repo.FindDelivery(deliveryID, businessID)
	if err != nil {
		t.Fatalf("FindDelivery after success: %v", err)
	}
	if stored.Status != DeliveryDelivered || stored.Attempt != 1 || stored.ResponseStatus != http.StatusOK || stored.ResponseBody != "ok" {
		t.Fatalf("delivered after manual retry = %+v", stored)
	}
}

type recordedWebhookRequest struct {
	Method      string
	Headers     http.Header
	Body        []byte
	ContentType string
}

func assertDeliveryState(t *testing.T, repo Repository, id, businessID uuid.UUID, status string, attempt, responseStatus int, errorPart string, nextAttempt time.Time) {
	t.Helper()
	delivery, err := repo.FindDelivery(id, businessID)
	if err != nil {
		t.Fatalf("FindDelivery failed: %v", err)
	}
	if delivery.Status != status || delivery.Attempt != attempt || delivery.ResponseStatus != responseStatus {
		t.Fatalf("delivery state = %+v, want status=%s attempt=%d response_status=%d", delivery, status, attempt, responseStatus)
	}
	if errorPart != "" && !strings.Contains(delivery.Error, errorPart) {
		t.Fatalf("delivery error = %q, want containing %q", delivery.Error, errorPart)
	}
	if !delivery.NextAttemptAt.Equal(nextAttempt) {
		t.Fatalf("delivery next_attempt_at = %v, want %v", delivery.NextAttemptAt, nextAttempt)
	}
}

func stringPtr(value string) *string { return &value }

func TestManagementHandlersIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, businessID := setupIntegrationsTestDB(t)
	cfg := testConfig()

	router := gin.New()
	api := router.Group("/api/v1", func(c *gin.Context) {
		c.Set(sharedmw.ContextBusinessIDKey, businessID.String())
		c.Next()
	})
	RegisterManagementRoutes(api, db, cfg)
	svc := NewService(NewRepository(db), cfg)

	exerciseAPIKeyManagement(t, router, svc, businessID)
	exerciseWebhookManagement(t, router, svc, businessID)
}

func exerciseAPIKeyManagement(t *testing.T, router *gin.Engine, svc Service, businessID uuid.UUID) {
	// API key create returns token once and hides hash.
	w := doJSON(router, http.MethodPost, "/api/v1/api-keys", `{"name":"POS","scopes":["sales:read","products:read"]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create key status = %d: %s", w.Code, w.Body.String())
	}
	var keyResp struct {
		Success bool `json:"success"`
		Data    struct {
			APIKey APIKey `json:"api_key"`
			Token  string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &keyResp); err != nil {
		t.Fatalf("decode key response: %v", err)
	}
	if !keyResp.Success || keyResp.Data.Token == "" || keyResp.Data.APIKey.ID == uuid.Nil ||
		keyResp.Data.APIKey.BusinessID != businessID || len(keyResp.Data.APIKey.Scopes) != 2 {
		t.Fatalf("create key response = %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "key_hash") || strings.Contains(w.Body.String(), keyResp.Data.APIKey.KeyHash) && keyResp.Data.APIKey.KeyHash != "" {
		t.Fatalf("create key leaked hash: %s", w.Body.String())
	}
	token := keyResp.Data.Token
	keyID := keyResp.Data.APIKey.ID

	// Invalid create returns 400.
	if w := doJSON(router, http.MethodPost, "/api/v1/api-keys", `{"name":"Bad","scopes":["admin:all"]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid scope status = %d, want 400", w.Code)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/api-keys", `{"name":"","scopes":["sales:read"]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("empty name status = %d, want 400", w.Code)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/api-keys", `{"name":"Bad","scopes":["sales:read"],"expires_at":"tomorrow"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid expiry status = %d, want 400", w.Code)
	}

	// List hides token.
	w = doJSON(router, http.MethodGet, "/api/v1/api-keys", "")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), token) {
		t.Fatalf("list keys status=%d body=%s", w.Code, w.Body.String())
	}

	// Rotate returns a new token and revokes the old one.
	w = doJSON(router, http.MethodPost, "/api/v1/api-keys/"+keyID.String()+"/rotate", "")
	if w.Code != http.StatusCreated {
		t.Fatalf("rotate key status = %d: %s", w.Code, w.Body.String())
	}
	var rotateResp struct {
		Data struct {
			APIKey APIKey `json:"api_key"`
			Token  string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rotateResp); err != nil {
		t.Fatalf("decode rotate response: %v", err)
	}
	if rotateResp.Data.Token == "" || rotateResp.Data.Token == token || rotateResp.Data.APIKey.ID == keyID {
		t.Fatalf("rotate response = %s", w.Body.String())
	}
	if _, err := svc.AuthenticateAPIKey(token); !errors.Is(err, ErrAPIKeyRevoked) {
		t.Fatalf("old token after rotate = %v, want ErrAPIKeyRevoked", err)
	}
	if _, err := svc.AuthenticateAPIKey(rotateResp.Data.Token); err != nil {
		t.Fatalf("rotated token rejected: %v", err)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/api-keys/"+keyID.String()+"/rotate", ""); w.Code != http.StatusConflict {
		t.Fatalf("rotate revoked key status = %d, want 409", w.Code)
	}
	if w := doJSON(router, http.MethodDelete, "/api/v1/api-keys/"+rotateResp.Data.APIKey.ID.String(), ""); w.Code != http.StatusNoContent {
		t.Fatalf("revoke key status = %d, want 204", w.Code)
	}
	if w := doJSON(router, http.MethodDelete, "/api/v1/api-keys/"+uuid.New().String(), ""); w.Code != http.StatusNotFound {
		t.Fatalf("revoke unknown key status = %d, want 404", w.Code)
	}
}

func exerciseWebhookManagement(t *testing.T, router *gin.Engine, svc Service, businessID uuid.UUID) {
	// Webhook create returns secret once and hides it from list/patch.
	w := doJSON(router, http.MethodPost, "/api/v1/webhooks", `{"url":"https://hooks.example.test/bos","events":["sale.created"]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create webhook status = %d: %s", w.Code, w.Body.String())
	}
	var webhookResp struct {
		Data struct {
			Subscription WebhookSubscription `json:"subscription"`
			Secret       string              `json:"secret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &webhookResp); err != nil {
		t.Fatalf("decode webhook response: %v", err)
	}
	if webhookResp.Data.Subscription.ID == uuid.Nil || !strings.HasPrefix(webhookResp.Data.Secret, "whsec_") ||
		webhookResp.Data.Subscription.Secret != "" {
		t.Fatalf("create webhook response = %s", w.Body.String())
	}
	webhookID := webhookResp.Data.Subscription.ID
	secret := webhookResp.Data.Secret
	var createMap map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &createMap); err != nil {
		t.Fatalf("decode map: %v", err)
	}
	subscriptionMap, _ := createMap["data"].(map[string]any)["subscription"].(map[string]any)
	if _, leaked := subscriptionMap["secret"]; leaked {
		t.Fatalf("create webhook leaked secret in subscription: %s", w.Body.String())
	}

	w = doJSON(router, http.MethodGet, "/api/v1/webhooks", "")
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("list webhooks status=%d body=%s", w.Code, w.Body.String())
	}

	w = doJSON(router, http.MethodPatch, "/api/v1/webhooks/"+webhookID.String(), `{"url":"http://localhost:9999/hook","events":["stock.low","payment.recorded"],"active":false}`)
	if w.Code != http.StatusOK {
		t.Fatalf("patch webhook status = %d: %s", w.Code, w.Body.String())
	}
	var patchResp struct {
		Data WebhookSubscription `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &patchResp); err != nil {
		t.Fatalf("decode patch response: %v", err)
	}
	patched := patchResp.Data
	if patched.URL != "http://localhost:9999/hook" || patched.Active || len(patched.Events) != 2 {
		t.Fatalf("patched subscription = %+v", patched)
	}
	if w := doJSON(router, http.MethodPatch, "/api/v1/webhooks/"+uuid.New().String(), `{"active":true}`); w.Code != http.StatusNotFound {
		t.Fatalf("patch missing webhook status = %d, want 404", w.Code)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/webhooks", `{"url":"ftp://bad","events":["sale.created"]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("create invalid webhook status = %d, want 400", w.Code)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/webhooks", `{"url":"https://hooks.example.test/x","events":[]}`); w.Code != http.StatusBadRequest {
		t.Fatalf("create empty event webhook status = %d, want 400", w.Code)
	}

	w = doJSON(router, http.MethodPost, "/api/v1/webhooks/"+webhookID.String()+"/rotate-secret", "")
	if w.Code != http.StatusOK {
		t.Fatalf("rotate webhook secret status = %d: %s", w.Code, w.Body.String())
	}
	var secretResp struct {
		Data struct {
			Subscription WebhookSubscription `json:"subscription"`
			Secret       string              `json:"secret"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &secretResp); err != nil {
		t.Fatalf("decode rotate secret: %v", err)
	}
	if secretResp.Data.Secret == "" || secretResp.Data.Secret == secret || secretResp.Data.Subscription.Secret != "" {
		t.Fatalf("rotate secret response = %s", w.Body.String())
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/webhooks/"+uuid.New().String()+"/rotate-secret", ""); w.Code != http.StatusNotFound {
		t.Fatalf("rotate missing webhook secret status = %d, want 404", w.Code)
	}

	// Re-enable the subscription and publish an event so delivery logs exist.
	if w := doJSON(router, http.MethodPatch, "/api/v1/webhooks/"+webhookID.String(), `{"active":true}`); w.Code != http.StatusOK {
		t.Fatalf("re-enable webhook status = %d: %s", w.Code, w.Body.String())
	}
	if err := svc.Publish(events.Event{BusinessID: businessID, Type: events.TypeStockLow, Data: map[string]any{"quantity": 1}}); err != nil {
		t.Fatalf("publish event: %v", err)
	}
	w = doJSON(router, http.MethodGet, "/api/v1/webhooks/"+webhookID.String()+"/deliveries?page=1&limit=5", "")
	if w.Code != http.StatusOK {
		t.Fatalf("list deliveries status = %d: %s", w.Code, w.Body.String())
	}
	var logsResp struct {
		Success bool `json:"success"`
		Data    struct {
			Deliveries []WebhookDelivery `json:"deliveries"`
			Pagination struct {
				Page  int   `json:"page"`
				Limit int   `json:"limit"`
				Total int64 `json:"total"`
			} `json:"pagination"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &logsResp); err != nil {
		t.Fatalf("decode deliveries: %v", err)
	}
	if len(logsResp.Data.Deliveries) != 1 || logsResp.Data.Pagination.Total != 1 ||
		logsResp.Data.Pagination.Page != 1 || logsResp.Data.Pagination.Limit != 5 {
		t.Fatalf("deliveries response = %s", w.Body.String())
	}
	if w := doJSON(router, http.MethodGet, "/api/v1/webhooks/"+webhookID.String()+"/deliveries?limit=500", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid deliveries limit status = %d, want 400", w.Code)
	}
	if w := doJSON(router, http.MethodGet, "/api/v1/webhooks/"+uuid.New().String()+"/deliveries", ""); w.Code != http.StatusNotFound {
		t.Fatalf("missing webhook deliveries status = %d, want 404", w.Code)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/webhook-deliveries/"+logsResp.Data.Deliveries[0].ID.String()+"/retry", ""); w.Code != http.StatusConflict {
		t.Fatalf("retry pending delivery status = %d, want 409", w.Code)
	}
	if w := doJSON(router, http.MethodPost, "/api/v1/webhook-deliveries/"+uuid.New().String()+"/retry", ""); w.Code != http.StatusNotFound {
		t.Fatalf("retry missing delivery status = %d, want 404", w.Code)
	}
	if w := doJSON(router, http.MethodDelete, "/api/v1/webhooks/"+webhookID.String(), ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete webhook status = %d, want 204", w.Code)
	}
	if w := doJSON(router, http.MethodDelete, "/api/v1/webhooks/"+webhookID.String(), ""); w.Code != http.StatusNotFound {
		t.Fatalf("delete missing webhook status = %d, want 404", w.Code)
	}
}

func TestPublicRoutesIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, businessID := setupIntegrationsTestDB(t)
	cfg := testConfig()
	cfg.APIRateLimitPerMinute = 120

	if err := products.NewRepository(db).Create(&products.Product{
		BusinessID: businessID, Name: "Cement", Unit: "bag", Price: 90000, CostPrice: 70000,
	}); err != nil {
		t.Fatalf("seed product: %v", err)
	}
	svc := NewService(NewRepository(db), cfg)
	_, productToken, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{Name: "catalog", Scopes: []string{ScopeProductsRead}})
	if err != nil {
		t.Fatalf("create product key: %v", err)
	}
	_, allToken, err := svc.CreateAPIKey(businessID, nil, CreateAPIKeyInput{
		Name: "all", Scopes: []string{ScopeProductsRead, ScopeSalesRead, ScopeInventoryRead, ScopeCustomersRead, ScopeSuppliersRead, ScopeAnalyticsRead},
	})
	if err != nil {
		t.Fatalf("create all-scope key: %v", err)
	}

	router := gin.New()
	RegisterPublicRoutes(router.Group("/api/v1"), db, cfg)

	w := doJSONWithKey(router, http.MethodGet, "/api/v1/public/products", productToken)
	if w.Code != http.StatusOK {
		t.Fatalf("public products status = %d: %s", w.Code, w.Body.String())
	}
	var productResp struct {
		Success bool `json:"success"`
		Data    []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &productResp); err != nil || !productResp.Success || len(productResp.Data) != 1 || productResp.Data[0].Name != "Cement" {
		t.Fatalf("public products response = %s, err=%v", w.Body.String(), err)
	}
	if w.Header().Get("X-RateLimit-Limit") != "120" || w.Header().Get("X-RateLimit-Remaining") != "119" {
		t.Fatalf("rate limit headers = %q / %q", w.Header().Get("X-RateLimit-Limit"), w.Header().Get("X-RateLimit-Remaining"))
	}
	if w := doJSONWithKey(router, http.MethodGet, "/api/v1/public/sales", productToken); w.Code != http.StatusForbidden {
		t.Fatalf("missing scope status = %d, want 403", w.Code)
	}
	if w := doJSON(router, http.MethodGet, "/api/v1/public/products", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d, want 401", w.Code)
	}
	for _, path := range []string{
		"/api/v1/public/products",
		"/api/v1/public/inventory/levels",
		"/api/v1/public/sales",
		"/api/v1/public/customers",
		"/api/v1/public/suppliers",
		"/api/v1/public/analytics/overview",
	} {
		w := doJSONWithKey(router, http.MethodGet, path, allToken)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s with all scopes status = %d: %s", path, w.Code, w.Body.String())
		}
	}

	// Public API responses stay scoped to the key's business.
	other := business.Business{ID: uuid.New(), Name: "Other Business"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("create other business: %v", err)
	}
	otherSvc := NewService(NewRepository(db), cfg)
	_, otherToken, err := otherSvc.CreateAPIKey(other.ID, nil, CreateAPIKeyInput{Name: "other", Scopes: []string{ScopeProductsRead}})
	if err != nil {
		t.Fatalf("create other key: %v", err)
	}
	w = doJSONWithKey(router, http.MethodGet, "/api/v1/public/products", otherToken)
	if w.Code != http.StatusOK {
		t.Fatalf("other business products status = %d: %s", w.Code, w.Body.String())
	}
	var otherResp struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &otherResp); err != nil || len(otherResp.Data) != 0 {
		t.Fatalf("other business products = %s, err=%v", w.Body.String(), err)
	}
}

func doJSON(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	return doJSONWithKey(router, method, path, "", body)
}

func doJSONWithKey(router *gin.Engine, method, path, apiKey string, bodies ...string) *httptest.ResponseRecorder {
	body := ""
	if len(bodies) > 0 {
		body = bodies[0]
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}
