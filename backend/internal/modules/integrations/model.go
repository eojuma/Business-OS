package integrations

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Delivery lifecycle states.
const (
	DeliveryPending   = "pending"
	DeliveryRetrying  = "retrying"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// JSON stores a JSON document in a PostgreSQL jsonb column.
type JSON json.RawMessage

// Value implements driver.Valuer so GORM writes valid jsonb.
func (j JSON) Value() (driver.Value, error) {
	if len(j) == 0 || string(j) == "null" {
		return nil, nil
	}
	return []byte(j), nil
}

// Scan implements sql.Scanner for jsonb columns.
func (j *JSON) Scan(value any) error {
	switch v := value.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append((*j)[:0], v...)
	case string:
		*j = JSON(v)
	default:
		return fmt.Errorf("integrations: unsupported JSON value %T", value)
	}
	return nil
}

// MarshalJSON keeps the stored document intact in API responses.
func (j JSON) MarshalJSON() ([]byte, error) {
	if len(j) == 0 || string(j) == "null" {
		return []byte("null"), nil
	}
	return j, nil
}

// UnmarshalJSON copies a raw JSON document into the value unchanged.
func (j *JSON) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		*j = nil
		return nil
	}
	*j = append((*j)[:0], data...)
	return nil
}

// StringList stores a string slice in a jsonb column.
type StringList []string

// Value implements driver.Valuer.
func (l StringList) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	encoded, err := json.Marshal([]string(l))
	if err != nil {
		return nil, err
	}
	return string(encoded), nil
}

// Scan implements sql.Scanner.
func (l *StringList) Scan(value any) error {
	var raw []byte
	switch v := value.(type) {
	case nil:
		*l = nil
		return nil
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("integrations: unsupported StringList value %T", value)
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	*l = out
	return nil
}

// MarshalJSON always emits a JSON array, never null.
func (l StringList) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(l))
}

// APIKey is a business-scoped credential for the public API. Only the hash of
// the full token is stored; the token is returned once on create and rotate.
type APIKey struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	CreatedBy  *uuid.UUID `gorm:"type:uuid" json:"created_by,omitempty"`
	Name       string     `gorm:"not null" json:"name"`
	Prefix     string     `gorm:"not null" json:"prefix"`
	KeyHash    string     `gorm:"not null" json:"-"`
	Scopes     StringList `gorm:"type:jsonb" json:"scopes"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (APIKey) TableName() string { return "api_keys" }

// Usable reports whether the key may authenticate requests at now.
func (k *APIKey) Usable(now time.Time) bool {
	if k == nil || k.RevokedAt != nil {
		return false
	}
	return k.ExpiresAt == nil || now.Before(*k.ExpiresAt)
}

// HasScope reports whether the key grants scope.
func (k *APIKey) HasScope(scope string) bool {
	if k == nil {
		return false
	}
	for _, candidate := range k.Scopes {
		if candidate == scope {
			return true
		}
	}
	return false
}

// WebhookSubscription is one business-owned webhook target and event filter.
// Secret is never serialized; it is returned only when created or rotated.
type WebhookSubscription struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	BusinessID uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	CreatedBy  *uuid.UUID `gorm:"type:uuid" json:"created_by,omitempty"`
	URL        string     `gorm:"not null" json:"url"`
	Secret     string     `gorm:"not null" json:"-"`
	Events     StringList `gorm:"type:jsonb" json:"events"`
	Active     bool       `gorm:"not null" json:"active"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (WebhookSubscription) TableName() string { return "webhook_subscriptions" }

// SubscribesTo reports whether the subscription filters in eventType.
func (s *WebhookSubscription) SubscribesTo(eventType string) bool {
	if s == nil {
		return false
	}
	for _, candidate := range s.Events {
		if candidate == eventType {
			return true
		}
	}
	return false
}

// WebhookDelivery is one delivery attempt log for a subscription event.
type WebhookDelivery struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	BusinessID     uuid.UUID  `gorm:"type:uuid;index;not null" json:"business_id"`
	SubscriptionID uuid.UUID  `gorm:"type:uuid;index;not null" json:"subscription_id"`
	EventType      string     `gorm:"not null" json:"event_type"`
	Payload        JSON       `gorm:"type:jsonb" json:"payload"`
	Status         string     `gorm:"not null" json:"status"`
	Attempt        int        `gorm:"not null" json:"attempt"`
	NextAttemptAt  time.Time  `json:"next_attempt_at"`
	ResponseStatus int        `gorm:"not null" json:"response_status"`
	ResponseBody   string     `gorm:"not null" json:"response_body"`
	Error          string     `gorm:"not null" json:"error"`
	DurationMS     int64      `gorm:"not null" json:"duration_ms"`
	DeliveredAt    *time.Time `json:"delivered_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (WebhookDelivery) TableName() string { return "webhook_deliveries" }

// ClaimedDelivery is a due delivery claimed by the dispatcher, including the
// subscription target and signing secret needed for the attempt.
type ClaimedDelivery struct {
	ID             uuid.UUID `gorm:"column:id"`
	BusinessID     uuid.UUID `gorm:"column:business_id"`
	SubscriptionID uuid.UUID `gorm:"column:subscription_id"`
	EventType      string    `gorm:"column:event_type"`
	Payload        JSON      `gorm:"column:payload"`
	Attempt        int       `gorm:"column:attempt"`
	URL            string    `gorm:"column:url"`
	Secret         string    `gorm:"column:secret"`
}

// DeliveryOutcome records the result of one delivery attempt.
type DeliveryOutcome struct {
	ID             uuid.UUID
	Status         string
	ResponseStatus int
	ResponseBody   string
	Error          string
	DurationMS     int64
	NextAttemptAt  *time.Time
	DeliveredAt    *time.Time
}
