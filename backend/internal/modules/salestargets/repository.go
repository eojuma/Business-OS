package salestargets

import (
	"context"
	"errors"
	"time"

	"github.com/businessos/backend/internal/shared/salesmetrics"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrTargetNotFound is returned when a target does not exist for the business.
var ErrTargetNotFound = errors.New("sales target not found")

// ErrCategoryNotFound is returned when no product uses the requested category.
var ErrCategoryNotFound = errors.New("category does not match any product in this business")

// ErrProductNotFound is returned when a product is missing from the business.
var ErrProductNotFound = errors.New("product not found in this business")

// ProductRef identifies a product and its current category.
type ProductRef struct {
	ID       uuid.UUID
	Name     string
	Category string
}

// Repository persists sales targets and alert markers.
type Repository interface {
	Create(ctx context.Context, target *Target) error
	FindByID(ctx context.Context, businessID, id uuid.UUID) (*Target, error)
	ListByMonth(ctx context.Context, businessID uuid.UUID, month time.Time) ([]Target, error)
	ListAllByMonth(ctx context.Context, month time.Time) ([]Target, error)
	Update(ctx context.Context, target *Target) error
	Delete(ctx context.Context, businessID, id uuid.UUID) error
	Product(ctx context.Context, businessID, productID uuid.UUID) (*ProductRef, error)
	ResolveCategory(ctx context.Context, businessID uuid.UUID, category string) (string, error)
	Snapshot(ctx context.Context, businessID uuid.UUID, from, to time.Time) (salesmetrics.Snapshot, error)
	ClaimAlertTx(tx *gorm.DB, targetID uuid.UUID, milestone string) (bool, error)
}

type repository struct{ db *gorm.DB }

// NewRepository creates a sales-target repository.
func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

const targetColumns = `t.id, t.business_id, t.month, t.scope, t.product_id,
	COALESCE(t.category, '') AS category, t.target_amount,
	t.alert_threshold_percent, t.created_at, t.updated_at,
	COALESCE(p.name, '') AS product_name`

func (r *repository) Create(ctx context.Context, target *Target) error {
	return r.db.WithContext(ctx).Create(target).Error
}

func (r *repository) FindByID(ctx context.Context, businessID, id uuid.UUID) (*Target, error) {
	var target Target
	err := r.db.WithContext(ctx).
		Table("sales_targets t").
		Select(targetColumns).
		Joins("LEFT JOIN products p ON p.id = t.product_id AND p.business_id = t.business_id").
		Where("t.id = ? AND t.business_id = ?", id, businessID).
		Take(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrTargetNotFound
	}
	if err != nil {
		return nil, err
	}
	return &target, nil
}

func (r *repository) ListByMonth(ctx context.Context, businessID uuid.UUID, month time.Time) ([]Target, error) {
	var targets []Target
	err := r.db.WithContext(ctx).
		Table("sales_targets t").
		Select(targetColumns).
		Joins("LEFT JOIN products p ON p.id = t.product_id AND p.business_id = t.business_id").
		Where("t.business_id = ? AND t.month = ?", businessID, month).
		Order("t.scope ASC, COALESCE(p.name, '') ASC, lower(COALESCE(t.category, '')) ASC, t.created_at ASC").
		Scan(&targets).Error
	return targets, err
}

func (r *repository) ListAllByMonth(ctx context.Context, month time.Time) ([]Target, error) {
	var targets []Target
	err := r.db.WithContext(ctx).
		Table("sales_targets t").
		Select(targetColumns).
		Joins("LEFT JOIN products p ON p.id = t.product_id AND p.business_id = t.business_id").
		Where("t.month = ?", month).
		Order("t.business_id ASC, t.scope ASC, t.created_at ASC").
		Scan(&targets).Error
	return targets, err
}

func (r *repository) Update(ctx context.Context, target *Target) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Target{}).
			Where("id = ? AND business_id = ?", target.ID, target.BusinessID).
			Updates(map[string]any{
				"month":                   target.Month,
				"scope":                   target.Scope,
				"product_id":              target.ProductID,
				"category":                target.Category,
				"target_amount":           target.TargetAmount,
				"alert_threshold_percent": target.AlertThresholdPercent,
				"updated_at":              time.Now().UTC(),
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrTargetNotFound
		}
		return tx.Exec("DELETE FROM sales_target_alerts WHERE target_id = ?", target.ID).Error
	})
}

func (r *repository) Delete(ctx context.Context, businessID, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Where("id = ? AND business_id = ?", id, businessID).
		Delete(&Target{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTargetNotFound
	}
	return nil
}

func (r *repository) Product(ctx context.Context, businessID, productID uuid.UUID) (*ProductRef, error) {
	var product ProductRef
	err := r.db.WithContext(ctx).
		Table("products").
		Select("id, name, category").
		Where("id = ? AND business_id = ?", productID, businessID).
		Take(&product).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrProductNotFound
	}
	if err != nil {
		return nil, err
	}
	return &product, nil
}

func (r *repository) ResolveCategory(ctx context.Context, businessID uuid.UUID, category string) (string, error) {
	var resolved string
	err := r.db.WithContext(ctx).
		Table("products").
		Select("btrim(category)").
		Where("business_id = ? AND btrim(category) <> '' AND lower(btrim(category)) = lower(?)", businessID, category).
		Order("category ASC").
		Limit(1).
		Scan(&resolved).Error
	if err != nil {
		return "", err
	}
	if resolved == "" {
		return "", ErrCategoryNotFound
	}
	return resolved, nil
}

// Snapshot computes net revenue for the business over [from, to).
func (r *repository) Snapshot(ctx context.Context, businessID uuid.UUID, from, to time.Time) (salesmetrics.Snapshot, error) {
	return salesmetrics.Load(r.db.WithContext(ctx), businessID, from, to, nil)
}

// ClaimAlertTx records a milestone once. It returns true only when this call
// inserted the marker, so the caller can create the notification in the same
// transaction without duplicate alerts.
func (r *repository) ClaimAlertTx(tx *gorm.DB, targetID uuid.UUID, milestone string) (bool, error) {
	res := tx.Exec(`
		INSERT INTO sales_target_alerts (target_id, milestone)
		VALUES (?, ?)
		ON CONFLICT (target_id, milestone) DO NOTHING`,
		targetID, milestone,
	)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
