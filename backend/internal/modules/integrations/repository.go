package integrations

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository persists API keys, webhook subscriptions and delivery logs.
type Repository interface {
	CreateAPIKey(key *APIKey) error
	FindAPIKeyByPrefix(prefix string) (*APIKey, error)
	FindAPIKey(id, businessID uuid.UUID) (*APIKey, error)
	ListAPIKeys(businessID uuid.UUID) ([]APIKey, error)
	RotateAPIKey(id, businessID uuid.UUID, replacement *APIKey, now time.Time) error
	RevokeAPIKey(id, businessID uuid.UUID, now time.Time) error
	TouchAPIKey(id uuid.UUID, now time.Time) error

	CreateSubscription(sub *WebhookSubscription) error
	ListSubscriptions(businessID uuid.UUID) ([]WebhookSubscription, error)
	FindSubscription(id, businessID uuid.UUID) (*WebhookSubscription, error)
	UpdateSubscription(sub *WebhookSubscription) error
	UpdateSubscriptionSecret(id, businessID uuid.UUID, secret string, now time.Time) error
	DeleteSubscription(id, businessID uuid.UUID) error
	MatchingSubscriptions(businessID uuid.UUID, eventType string) ([]WebhookSubscription, error)
	EnqueueDeliveries(deliveries []WebhookDelivery) error
	ListDeliveries(businessID, subscriptionID uuid.UUID, page, limit int) ([]WebhookDelivery, int64, error)
	FindDelivery(id, businessID uuid.UUID) (*WebhookDelivery, error)
	ResetDelivery(id, businessID uuid.UUID, now time.Time) error

	ClaimDueDeliveries(now time.Time, limit, maxAttempts int) ([]ClaimedDelivery, error)
	CompleteDelivery(outcome DeliveryOutcome) error
}

type repository struct {
	db *gorm.DB
}

// NewRepository builds a Repository backed by Postgres.
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) CreateAPIKey(key *APIKey) error {
	return r.db.Create(key).Error
}

func (r *repository) FindAPIKeyByPrefix(prefix string) (*APIKey, error) {
	var key APIKey
	if err := r.db.Where("prefix = ?", prefix).First(&key).Error; err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *repository) FindAPIKey(id, businessID uuid.UUID) (*APIKey, error) {
	var key APIKey
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&key).Error; err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *repository) ListAPIKeys(businessID uuid.UUID) ([]APIKey, error) {
	keys := make([]APIKey, 0)
	err := r.db.Where("business_id = ?", businessID).Order("created_at DESC, id DESC").Find(&keys).Error
	return keys, err
}

func (r *repository) RotateAPIKey(id, businessID uuid.UUID, replacement *APIKey, now time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var current APIKey
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND business_id = ?", id, businessID).
			First(&current).Error; err != nil {
			return err
		}
		if current.RevokedAt != nil {
			return ErrAPIKeyRevoked
		}
		if err := tx.Model(&APIKey{}).
			Where("id = ? AND business_id = ?", id, businessID).
			Update("revoked_at", now).Error; err != nil {
			return err
		}
		replacement.BusinessID = businessID
		return tx.Create(replacement).Error
	})
}

func (r *repository) RevokeAPIKey(id, businessID uuid.UUID, now time.Time) error {
	return r.db.Model(&APIKey{}).
		Where("id = ? AND business_id = ? AND revoked_at IS NULL", id, businessID).
		Update("revoked_at", now).Error
}

func (r *repository) TouchAPIKey(id uuid.UUID, now time.Time) error {
	return r.db.Model(&APIKey{}).Where("id = ?", id).Update("last_used_at", now).Error
}

func (r *repository) CreateSubscription(sub *WebhookSubscription) error {
	return r.db.Create(sub).Error
}

func (r *repository) ListSubscriptions(businessID uuid.UUID) ([]WebhookSubscription, error) {
	subs := make([]WebhookSubscription, 0)
	err := r.db.Where("business_id = ?", businessID).Order("created_at DESC, id DESC").Find(&subs).Error
	return subs, err
}

func (r *repository) FindSubscription(id, businessID uuid.UUID) (*WebhookSubscription, error) {
	var sub WebhookSubscription
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&sub).Error; err != nil {
		return nil, err
	}
	return &sub, nil
}

func (r *repository) UpdateSubscription(sub *WebhookSubscription) error {
	return r.db.Model(&WebhookSubscription{}).
		Where("id = ? AND business_id = ?", sub.ID, sub.BusinessID).
		Updates(map[string]any{
			"url":        sub.URL,
			"events":     sub.Events,
			"active":     sub.Active,
			"updated_at": sub.UpdatedAt,
		}).Error
}

func (r *repository) UpdateSubscriptionSecret(id, businessID uuid.UUID, secret string, now time.Time) error {
	return r.db.Model(&WebhookSubscription{}).
		Where("id = ? AND business_id = ?", id, businessID).
		Updates(map[string]any{"secret": secret, "updated_at": now}).Error
}

func (r *repository) DeleteSubscription(id, businessID uuid.UUID) error {
	result := r.db.Where("id = ? AND business_id = ?", id, businessID).Delete(&WebhookSubscription{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *repository) MatchingSubscriptions(businessID uuid.UUID, eventType string) ([]WebhookSubscription, error) {
	filter, err := json.Marshal([]string{eventType})
	if err != nil {
		return nil, err
	}
	subs := make([]WebhookSubscription, 0)
	err = r.db.Where("business_id = ? AND active = ? AND events @> ?::jsonb", businessID, true, string(filter)).
		Order("created_at ASC, id ASC").
		Find(&subs).Error
	return subs, err
}

func (r *repository) EnqueueDeliveries(deliveries []WebhookDelivery) error {
	if len(deliveries) == 0 {
		return nil
	}
	return r.db.Create(&deliveries).Error
}

func (r *repository) ListDeliveries(businessID, subscriptionID uuid.UUID, page, limit int) ([]WebhookDelivery, int64, error) {
	base := r.db.Model(&WebhookDelivery{}).Where("business_id = ? AND subscription_id = ?", businessID, subscriptionID)
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	deliveries := make([]WebhookDelivery, 0)
	offset := (page - 1) * limit
	err := r.db.Where("business_id = ? AND subscription_id = ?", businessID, subscriptionID).
		Order("created_at DESC, id DESC").
		Limit(limit).Offset(offset).
		Find(&deliveries).Error
	return deliveries, total, err
}

func (r *repository) FindDelivery(id, businessID uuid.UUID) (*WebhookDelivery, error) {
	var delivery WebhookDelivery
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&delivery).Error; err != nil {
		return nil, err
	}
	return &delivery, nil
}

func (r *repository) ResetDelivery(id, businessID uuid.UUID, now time.Time) error {
	return r.db.Model(&WebhookDelivery{}).
		Where("id = ? AND business_id = ?", id, businessID).
		Updates(map[string]any{
			"status":          DeliveryPending,
			"attempt":         0,
			"next_attempt_at": now,
			"response_status": 0,
			"response_body":   "",
			"error":           "",
			"duration_ms":     0,
			"updated_at":      now,
		}).Error
}

func (r *repository) ClaimDueDeliveries(now time.Time, limit, maxAttempts int) ([]ClaimedDelivery, error) {
	claims := make([]ClaimedDelivery, 0)
	err := r.db.Raw(`
		WITH due AS (
			SELECT d.id
			FROM webhook_deliveries d
			JOIN webhook_subscriptions s ON s.id = d.subscription_id
			WHERE s.active = TRUE
			  AND d.status IN ('pending', 'retrying')
			  AND d.next_attempt_at <= ?
			  AND d.attempt < ?
			ORDER BY d.next_attempt_at ASC, d.id ASC
			FOR UPDATE OF d SKIP LOCKED
			LIMIT ?
		)
		UPDATE webhook_deliveries d
		SET attempt = d.attempt + 1,
		    updated_at = ?
		FROM due, webhook_subscriptions s
		WHERE d.id = due.id AND s.id = d.subscription_id
		RETURNING d.id, d.business_id, d.subscription_id, d.event_type, d.payload, d.attempt, s.url, s.secret
	`, now, maxAttempts, limit, now).Scan(&claims).Error
	return claims, err
}

func (r *repository) CompleteDelivery(outcome DeliveryOutcome) error {
	updates := map[string]any{
		"status":          outcome.Status,
		"response_status": outcome.ResponseStatus,
		"response_body":   outcome.ResponseBody,
		"error":           outcome.Error,
		"duration_ms":     outcome.DurationMS,
		"updated_at":      time.Now().UTC(),
	}
	if outcome.NextAttemptAt != nil {
		updates["next_attempt_at"] = *outcome.NextAttemptAt
	}
	if outcome.DeliveredAt != nil {
		updates["delivered_at"] = *outcome.DeliveredAt
	}
	return r.db.Model(&WebhookDelivery{}).Where("id = ?", outcome.ID).Updates(updates).Error
}
