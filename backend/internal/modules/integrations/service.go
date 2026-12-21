package integrations

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidAPIKey        = errors.New("invalid API key")
	ErrAPIKeyRevoked        = errors.New("API key has been revoked")
	ErrAPIKeyExpired        = errors.New("API key has expired")
	ErrAPIKeyNotFound       = errors.New("API key not found")
	ErrSubscriptionNotFound = errors.New("webhook subscription not found")
	ErrDeliveryNotFound     = errors.New("webhook delivery not found")
	ErrDeliveryNotRetryable = errors.New("only failed webhook deliveries can be retried")
	ErrInvalidAPIKeyName    = errors.New("invalid API key name")
	ErrInvalidAPIKeyExpiry  = errors.New("invalid API key expiry")
	ErrInvalidWebhookURL    = errors.New("invalid webhook URL")
	ErrInvalidWebhookEvents = errors.New("invalid webhook events")
)

// CreateAPIKeyInput describes a new business-scoped public API key.
type CreateAPIKeyInput struct {
	Name      string
	Scopes    []string
	ExpiresAt *time.Time
}

// SubscriptionInput creates a webhook subscription.
type SubscriptionInput struct {
	URL    string
	Events []string
	Active *bool
}

// SubscriptionUpdate changes a webhook subscription. Nil fields stay as-is.
type SubscriptionUpdate struct {
	URL    *string
	Events []string
	Active *bool
}

// Service manages API keys and webhook subscriptions and publishes domain
// events as queued webhook deliveries.
type Service interface {
	events.Publisher

	CreateAPIKey(businessID uuid.UUID, createdBy *uuid.UUID, input CreateAPIKeyInput) (*APIKey, string, error)
	ListAPIKeys(businessID uuid.UUID) ([]APIKey, error)
	RotateAPIKey(id, businessID uuid.UUID) (*APIKey, string, error)
	RevokeAPIKey(id, businessID uuid.UUID) error
	AuthenticateAPIKey(token string) (*APIKey, error)

	CreateSubscription(businessID uuid.UUID, createdBy *uuid.UUID, input SubscriptionInput) (*WebhookSubscription, string, error)
	ListSubscriptions(businessID uuid.UUID) ([]WebhookSubscription, error)
	UpdateSubscription(id, businessID uuid.UUID, input SubscriptionUpdate) (*WebhookSubscription, error)
	DeleteSubscription(id, businessID uuid.UUID) error
	RotateSubscriptionSecret(id, businessID uuid.UUID) (*WebhookSubscription, string, error)
	ListDeliveries(businessID, subscriptionID uuid.UUID, page, limit int) ([]WebhookDelivery, int64, error)
	RetryDelivery(id, businessID uuid.UUID) (*WebhookDelivery, error)
}

type service struct {
	repo         Repository
	requireHTTPS bool
	now          func() time.Time
}

// NewService builds the integrations service. cfg tunes production URL rules.
func NewService(repo Repository, cfg *config.Config) Service {
	return &service{
		repo:         repo,
		requireHTTPS: cfg != nil && cfg.IsProduction(),
		now:          func() time.Time { return time.Now().UTC() },
	}
}

func (s *service) CreateAPIKey(businessID uuid.UUID, createdBy *uuid.UUID, input CreateAPIKeyInput) (*APIKey, string, error) {
	now := s.now()
	name, err := normalizeKeyName(input.Name)
	if err != nil {
		return nil, "", err
	}
	scopes, err := NormalizeScopes(input.Scopes)
	if err != nil {
		return nil, "", err
	}
	expiresAt, err := normalizeExpiry(input.ExpiresAt, now)
	if err != nil {
		return nil, "", err
	}
	token, prefix, hash, err := generateAPIKey()
	if err != nil {
		return nil, "", err
	}
	key := &APIKey{
		ID:         uuid.New(),
		BusinessID: businessID,
		CreatedBy:  createdBy,
		Name:       name,
		Prefix:     prefix,
		KeyHash:    hash,
		Scopes:     scopes,
		ExpiresAt:  expiresAt,
		CreatedAt:  now,
	}
	if err := s.repo.CreateAPIKey(key); err != nil {
		return nil, "", err
	}
	return key, token, nil
}

func (s *service) ListAPIKeys(businessID uuid.UUID) ([]APIKey, error) {
	return s.repo.ListAPIKeys(businessID)
}

func (s *service) RotateAPIKey(id, businessID uuid.UUID) (*APIKey, string, error) {
	now := s.now()
	current, err := s.repo.FindAPIKey(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if current.RevokedAt != nil {
		return nil, "", ErrAPIKeyRevoked
	}
	token, prefix, hash, err := generateAPIKey()
	if err != nil {
		return nil, "", err
	}
	// Preserve an expiry that is still in the future; an expired key rotates
	// to one without an expiry so the replacement is immediately usable.
	expiresAt := current.ExpiresAt
	if expiresAt != nil && !expiresAt.After(now) {
		expiresAt = nil
	}
	replacement := &APIKey{
		ID:         uuid.New(),
		BusinessID: businessID,
		CreatedBy:  current.CreatedBy,
		Name:       current.Name,
		Prefix:     prefix,
		KeyHash:    hash,
		Scopes:     current.Scopes,
		ExpiresAt:  expiresAt,
		CreatedAt:  now,
	}
	if err := s.repo.RotateAPIKey(id, businessID, replacement, now); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", ErrAPIKeyNotFound
		}
		return nil, "", err
	}
	return replacement, token, nil
}

func (s *service) RevokeAPIKey(id, businessID uuid.UUID) error {
	current, err := s.repo.FindAPIKey(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrAPIKeyNotFound
	}
	if err != nil {
		return err
	}
	if current.RevokedAt != nil {
		return nil
	}
	return s.repo.RevokeAPIKey(id, businessID, s.now())
}

func (s *service) AuthenticateAPIKey(token string) (*APIKey, error) {
	prefix, ok := parseAPIKeyPrefix(token)
	if !ok {
		return nil, ErrInvalidAPIKey
	}
	key, err := s.repo.FindAPIKeyByPrefix(prefix)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvalidAPIKey
	}
	if err != nil {
		return nil, err
	}
	if !apiKeyHashMatches(key.KeyHash, token) {
		return nil, ErrInvalidAPIKey
	}
	if key.RevokedAt != nil {
		return nil, ErrAPIKeyRevoked
	}
	now := s.now()
	if key.ExpiresAt != nil && !now.Before(*key.ExpiresAt) {
		return nil, ErrAPIKeyExpired
	}
	if err := s.repo.TouchAPIKey(key.ID, now); err == nil {
		key.LastUsedAt = &now
	}
	return key, nil
}

func (s *service) CreateSubscription(businessID uuid.UUID, createdBy *uuid.UUID, input SubscriptionInput) (*WebhookSubscription, string, error) {
	now := s.now()
	webhookURL, err := validateWebhookURL(input.URL, s.requireHTTPS)
	if err != nil {
		return nil, "", err
	}
	eventList, err := normalizeEvents(input.Events)
	if err != nil {
		return nil, "", err
	}
	secret, err := generateWebhookSecret()
	if err != nil {
		return nil, "", err
	}
	active := true
	if input.Active != nil {
		active = *input.Active
	}
	sub := &WebhookSubscription{
		ID:         uuid.New(),
		BusinessID: businessID,
		CreatedBy:  createdBy,
		URL:        webhookURL,
		Secret:     secret,
		Events:     eventList,
		Active:     active,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.repo.CreateSubscription(sub); err != nil {
		return nil, "", err
	}
	return sub, secret, nil
}

func (s *service) ListSubscriptions(businessID uuid.UUID) ([]WebhookSubscription, error) {
	return s.repo.ListSubscriptions(businessID)
}

func (s *service) UpdateSubscription(id, businessID uuid.UUID, input SubscriptionUpdate) (*WebhookSubscription, error) {
	sub, err := s.repo.FindSubscription(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSubscriptionNotFound
	}
	if err != nil {
		return nil, err
	}
	if input.URL != nil {
		webhookURL, err := validateWebhookURL(*input.URL, s.requireHTTPS)
		if err != nil {
			return nil, err
		}
		sub.URL = webhookURL
	}
	if input.Events != nil {
		eventList, err := normalizeEvents(input.Events)
		if err != nil {
			return nil, err
		}
		sub.Events = eventList
	}
	if input.Active != nil {
		sub.Active = *input.Active
	}
	sub.UpdatedAt = s.now()
	if err := s.repo.UpdateSubscription(sub); err != nil {
		return nil, err
	}
	return sub, nil
}

func (s *service) DeleteSubscription(id, businessID uuid.UUID) error {
	err := s.repo.DeleteSubscription(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSubscriptionNotFound
	}
	return err
}

func (s *service) RotateSubscriptionSecret(id, businessID uuid.UUID) (*WebhookSubscription, string, error) {
	sub, err := s.repo.FindSubscription(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", ErrSubscriptionNotFound
	}
	if err != nil {
		return nil, "", err
	}
	secret, err := generateWebhookSecret()
	if err != nil {
		return nil, "", err
	}
	now := s.now()
	if err := s.repo.UpdateSubscriptionSecret(id, businessID, secret, now); err != nil {
		return nil, "", err
	}
	sub.Secret = secret
	sub.UpdatedAt = now
	return sub, secret, nil
}

func (s *service) ListDeliveries(businessID, subscriptionID uuid.UUID, page, limit int) ([]WebhookDelivery, int64, error) {
	if _, err := s.repo.FindSubscription(subscriptionID, businessID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, 0, ErrSubscriptionNotFound
		}
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.ListDeliveries(businessID, subscriptionID, page, limit)
}

func (s *service) RetryDelivery(id, businessID uuid.UUID) (*WebhookDelivery, error) {
	delivery, err := s.repo.FindDelivery(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDeliveryNotFound
	}
	if err != nil {
		return nil, err
	}
	if delivery.Status != DeliveryFailed {
		return nil, ErrDeliveryNotRetryable
	}
	now := s.now()
	if err := s.repo.ResetDelivery(id, businessID, now); err != nil {
		return nil, err
	}
	delivery.Status = DeliveryPending
	delivery.Attempt = 0
	delivery.NextAttemptAt = now
	delivery.ResponseStatus = 0
	delivery.ResponseBody = ""
	delivery.Error = ""
	delivery.DurationMS = 0
	delivery.UpdatedAt = now
	return delivery, nil
}

// Publish queues one delivery per active subscription that subscribes to the
// event type. A business without matching subscriptions is a no-op.
func (s *service) Publish(event events.Event) error {
	return publishEvent(s.repo, s.now, event)
}

func publishEvent(repo Repository, now func() time.Time, event events.Event) error {
	if !events.IsValidType(event.Type) {
		return fmt.Errorf("%w: %q", ErrInvalidWebhookEvents, event.Type)
	}
	subs, err := repo.MatchingSubscriptions(event.BusinessID, event.Type)
	if err != nil {
		return err
	}
	if len(subs) == 0 {
		return nil
	}
	createdAt := now().UTC()
	data := event.Data
	if data == nil {
		data = map[string]any{}
	}
	deliveries := make([]WebhookDelivery, 0, len(subs))
	for _, sub := range subs {
		if !sub.Active || !sub.SubscribesTo(event.Type) {
			continue
		}
		id := uuid.New()
		body, err := json.Marshal(struct {
			ID        uuid.UUID `json:"id"`
			Type      string    `json:"type"`
			CreatedAt time.Time `json:"created_at"`
			Data      any       `json:"data"`
		}{
			ID:        id,
			Type:      event.Type,
			CreatedAt: createdAt,
			Data:      data,
		})
		if err != nil {
			return err
		}
		deliveries = append(deliveries, WebhookDelivery{
			ID:             id,
			BusinessID:     event.BusinessID,
			SubscriptionID: sub.ID,
			EventType:      event.Type,
			Payload:        JSON(body),
			Status:         DeliveryPending,
			Attempt:        0,
			NextAttemptAt:  createdAt,
			CreatedAt:      createdAt,
			UpdatedAt:      createdAt,
		})
	}
	return repo.EnqueueDeliveries(deliveries)
}

// publisher is the module's events.Publisher entry point for business modules
// that only need to enqueue webhook deliveries.
type publisher struct {
	repo Repository
	now  func() time.Time
}

// NewPublisher returns an events.Publisher backed by db.
func NewPublisher(db *gorm.DB) events.Publisher {
	return &publisher{
		repo: NewRepository(db),
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (p *publisher) Publish(event events.Event) error {
	return publishEvent(p.repo, p.now, event)
}

func normalizeKeyName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", fmt.Errorf("%w: name must be 1-100 characters", ErrInvalidAPIKeyName)
	}
	return name, nil
}

func normalizeExpiry(expiresAt *time.Time, now time.Time) (*time.Time, error) {
	if expiresAt == nil {
		return nil, nil
	}
	utc := expiresAt.UTC()
	if !utc.After(now) {
		return nil, fmt.Errorf("%w: expires_at must be in the future", ErrInvalidAPIKeyExpiry)
	}
	return &utc, nil
}

func normalizeEvents(eventsIn []string) (StringList, error) {
	if len(eventsIn) == 0 {
		return nil, fmt.Errorf("%w: at least one event is required", ErrInvalidWebhookEvents)
	}
	seen := make(map[string]bool, len(eventsIn))
	out := make(StringList, 0, len(eventsIn))
	for _, raw := range eventsIn {
		eventType := strings.TrimSpace(raw)
		if !events.IsValidType(eventType) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidWebhookEvents, eventType)
		}
		if seen[eventType] {
			continue
		}
		seen[eventType] = true
		out = append(out, eventType)
	}
	return out, nil
}

func validateWebhookURL(raw string, requireHTTPS bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.Parse(trimmed)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" {
		return "", fmt.Errorf("%w: must be an absolute URL", ErrInvalidWebhookURL)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("%w: scheme must be http or https", ErrInvalidWebhookURL)
	}
	if parsed.User != nil {
		return "", fmt.Errorf("%w: credentials are not allowed in the URL", ErrInvalidWebhookURL)
	}
	if requireHTTPS {
		if scheme != "https" {
			return "", fmt.Errorf("%w: https is required in production", ErrInvalidWebhookURL)
		}
		if isPrivateWebhookHost(parsed.Hostname()) {
			return "", fmt.Errorf("%w: private and loopback hosts are not allowed in production", ErrInvalidWebhookURL)
		}
	}
	parsed.Scheme = scheme
	return parsed.String(), nil
}

func isPrivateWebhookHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") ||
		strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".internal") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
	}
	return false
}
