package salestargets

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/businessos/backend/internal/shared/salesmetrics"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrInvalidMonth        = errors.New("month must use YYYY-MM")
	ErrInvalidScope        = errors.New("scope must be business, product or category")
	ErrInvalidTarget       = errors.New("target does not match the selected scope")
	ErrInvalidTargetAmount = errors.New("target amount must be greater than zero")
	ErrInvalidThreshold    = errors.New("alert threshold must be between 1 and 100")
	ErrInvalidProduct      = errors.New("product does not belong to this business")
	ErrInvalidCategory     = errors.New("category does not match any product in this business")
	ErrDuplicateTarget     = errors.New("a target already exists for this month and scope")
)

// MonthFormat is the wire format for a monthly target.
const MonthFormat = "2006-01"

// CreateInput is the request to create a monthly target.
type CreateInput struct {
	BusinessID            uuid.UUID
	Month                 string
	Scope                 string
	ProductID             *uuid.UUID
	Category              string
	TargetAmount          int64
	AlertThresholdPercent *int
}

// UpdateInput changes the amount and alert threshold of an existing target.
type UpdateInput struct {
	TargetAmount          *int64
	AlertThresholdPercent *int
}

// Service manages monthly sales targets and their progress.
type Service interface {
	List(businessID uuid.UUID, month string) ([]TargetView, error)
	Create(input CreateInput) (*TargetView, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*TargetView, error)
	Delete(id, businessID uuid.UUID) error
}

type service struct{ repo Repository }

// NewService creates a sales-target service.
func NewService(repo Repository) Service { return &service{repo: repo} }

// ParseMonth accepts YYYY-MM and returns the first day in UTC. An empty value
// selects the current UTC month.
func ParseMonth(raw string) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		now := time.Now().UTC()
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC), nil
	}
	parsed, err := time.Parse(MonthFormat, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, ErrInvalidMonth
	}
	return time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC), nil
}

func validateScope(scope string, productID *uuid.UUID, category string) error {
	category = strings.TrimSpace(category)
	switch scope {
	case ScopeBusiness:
		if productID != nil || category != "" {
			return ErrInvalidTarget
		}
	case ScopeProduct:
		if productID == nil || category != "" {
			return ErrInvalidTarget
		}
	case ScopeCategory:
		if productID != nil || category == "" {
			return ErrInvalidTarget
		}
	default:
		return ErrInvalidScope
	}
	return nil
}

func (s *service) List(businessID uuid.UUID, month string) ([]TargetView, error) {
	monthStart, err := ParseMonth(month)
	if err != nil {
		return nil, err
	}
	targets, err := s.repo.ListByMonth(context.Background(), businessID, monthStart)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.repo.Snapshot(
		context.Background(),
		businessID,
		monthStart,
		monthStart.AddDate(0, 1, 0),
	)
	if err != nil {
		return nil, err
	}
	views := make([]TargetView, 0, len(targets))
	for _, target := range targets {
		views = append(views, buildView(target, snapshot))
	}
	return views, nil
}

func (s *service) Create(input CreateInput) (*TargetView, error) {
	monthStart, err := ParseMonth(input.Month)
	if err != nil {
		return nil, err
	}
	scope := strings.TrimSpace(input.Scope)
	category := strings.TrimSpace(input.Category)
	if err := validateScope(scope, input.ProductID, category); err != nil {
		return nil, err
	}
	if input.TargetAmount <= 0 {
		return nil, ErrInvalidTargetAmount
	}
	threshold := 80
	if input.AlertThresholdPercent != nil {
		threshold = *input.AlertThresholdPercent
	}
	if threshold < 1 || threshold > 100 {
		return nil, ErrInvalidThreshold
	}

	target := &Target{
		BusinessID:            input.BusinessID,
		Month:                 monthStart,
		Scope:                 scope,
		ProductID:             input.ProductID,
		Category:              "",
		TargetAmount:          input.TargetAmount,
		AlertThresholdPercent: threshold,
	}
	switch scope {
	case ScopeProduct:
		product, err := s.repo.Product(context.Background(), input.BusinessID, *input.ProductID)
		if errors.Is(err, ErrProductNotFound) {
			return nil, ErrInvalidProduct
		}
		if err != nil {
			return nil, err
		}
		target.ProductName = product.Name
	case ScopeCategory:
		resolved, err := s.repo.ResolveCategory(context.Background(), input.BusinessID, category)
		if errors.Is(err, ErrCategoryNotFound) {
			return nil, ErrInvalidCategory
		}
		if err != nil {
			return nil, err
		}
		target.Category = resolved
	}

	if err := s.repo.Create(context.Background(), target); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrDuplicateTarget
		}
		return nil, err
	}
	return s.viewTarget(*target)
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*TargetView, error) {
	target, err := s.repo.FindByID(context.Background(), businessID, id)
	if err != nil {
		return nil, err
	}
	if input.TargetAmount != nil {
		target.TargetAmount = *input.TargetAmount
	}
	if input.AlertThresholdPercent != nil {
		target.AlertThresholdPercent = *input.AlertThresholdPercent
	}
	if target.TargetAmount <= 0 {
		return nil, ErrInvalidTargetAmount
	}
	if target.AlertThresholdPercent < 1 || target.AlertThresholdPercent > 100 {
		return nil, ErrInvalidThreshold
	}
	if err := s.repo.Update(context.Background(), target); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrDuplicateTarget
		}
		return nil, err
	}
	return s.viewTarget(*target)
}

func (s *service) Delete(id, businessID uuid.UUID) error {
	return s.repo.Delete(context.Background(), businessID, id)
}

func (s *service) viewTarget(target Target) (*TargetView, error) {
	snapshot, err := s.repo.Snapshot(
		context.Background(),
		target.BusinessID,
		target.Month,
		target.Month.AddDate(0, 1, 0),
	)
	if err != nil {
		return nil, err
	}
	view := buildView(target, snapshot)
	return &view, nil
}

// ActualForTarget selects the matching net-revenue actual for a target scope.
func ActualForTarget(target Target, snapshot salesmetrics.Snapshot) int64 {
	switch target.Scope {
	case ScopeProduct:
		if target.ProductID != nil {
			return snapshot.ByProduct[*target.ProductID].Revenue
		}
		return 0
	case ScopeCategory:
		return snapshot.ByCategory[salesmetrics.NormalizeCategory(target.Category)]
	default:
		return snapshot.BusinessRevenue
	}
}

func buildView(target Target, snapshot salesmetrics.Snapshot) TargetView {
	actual := ActualForTarget(target, snapshot)
	progress := CalculateProgress(target.TargetAmount, actual, target.AlertThresholdPercent)
	return TargetView{
		ID:                    target.ID,
		Month:                 target.Month.UTC().Format(MonthFormat),
		Scope:                 target.Scope,
		ProductID:             target.ProductID,
		ProductName:           target.ProductName,
		Category:              target.Category,
		TargetAmount:          target.TargetAmount,
		AlertThresholdPercent: target.AlertThresholdPercent,
		ActualAmount:          progress.ActualAmount,
		RemainingAmount:       progress.RemainingAmount,
		ProgressPercent:       progress.ProgressPercent,
		ThresholdReached:      progress.ThresholdReached,
		Achieved:              progress.Achieved,
		Status:                progress.Status,
		CreatedAt:             target.CreatedAt,
		UpdatedAt:             target.UpdatedAt,
	}
}
