package pricing

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	// ErrNotFound is returned when a rule or promo does not belong to the business.
	ErrNotFound = errors.New("record not found")
	// ErrInvalidRule is returned when a discount rule fails validation.
	ErrInvalidRule = errors.New("invalid discount rule")
	// ErrInvalidPromoCode is returned when a promo code fails validation.
	ErrInvalidPromoCode = errors.New("invalid promo code")
	// ErrPromoCodeExists is returned when a business already has that code.
	ErrPromoCodeExists = errors.New("promo code already exists")
	// ErrInvalidLoyaltySettings is returned when loyalty configuration is out of range.
	ErrInvalidLoyaltySettings = errors.New("invalid loyalty settings")
)

var promoCodes = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{2,31}$`)

// Quoter is the narrow sales-facing surface of the pricing service.
type Quoter interface {
	Quote(ctx context.Context, input QuoteInput) (Quote, error)
	CommitTx(tx *gorm.DB, input *CommitInput) error
}

// Service owns pricing configuration and quote evaluation.
type Service interface {
	Quoter

	ListRules(ctx context.Context, businessID uuid.UUID) ([]Rule, error)
	CreateRule(ctx context.Context, businessID uuid.UUID, input RuleInput) (*Rule, error)
	UpdateRule(ctx context.Context, businessID, id uuid.UUID, input RuleUpdate) (*Rule, error)
	DeactivateRule(ctx context.Context, businessID, id uuid.UUID) (*Rule, error)

	ListPromoCodes(ctx context.Context, businessID uuid.UUID) ([]PromoCode, error)
	CreatePromoCode(ctx context.Context, businessID uuid.UUID, input PromoInput) (*PromoCode, error)
	UpdatePromoCode(ctx context.Context, businessID, id uuid.UUID, input PromoUpdate) (*PromoCode, error)
	DeactivatePromoCode(ctx context.Context, businessID, id uuid.UUID) (*PromoCode, error)

	GetLoyaltySettings(ctx context.Context, businessID uuid.UUID) (LoyaltySettings, error)
	UpdateLoyaltySettings(ctx context.Context, businessID uuid.UUID, input LoyaltySettingsUpdate) (*LoyaltySettings, error)
}

type service struct {
	repo Repository
}

// NewService creates a pricing service.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

// RuleInput creates a volume discount rule.
type RuleInput struct {
	Name         string
	Scope        Scope
	ProductID    *uuid.UUID
	Category     string
	MinQuantity  int64
	DiscountType DiscountType
	Value        int64
	Priority     int
}

// RuleUpdate patches a rule. Nil fields keep the existing value.
type RuleUpdate struct {
	Name         *string
	Scope        *Scope
	ProductID    *uuid.UUID
	Category     *string
	MinQuantity  *int64
	DiscountType *DiscountType
	Value        *int64
	Priority     *int
	Active       *bool
}

// PromoInput creates a promo code.
type PromoInput struct {
	Code         string
	Description  string
	DiscountType DiscountType
	Value        int64
	MinSubtotal  int64
	StartsAt     *time.Time
	EndsAt       *time.Time
	MaxUses      int64
}

// PromoUpdate patches a promo code. OptionalTime fields allow clearing dates.
type PromoUpdate struct {
	Code         *string
	Description  *string
	DiscountType *DiscountType
	Value        *int64
	MinSubtotal  *int64
	StartsAt     OptionalTime
	EndsAt       OptionalTime
	MaxUses      *int64
	Active       *bool
}

// LoyaltySettingsUpdate patches loyalty configuration.
type LoyaltySettingsUpdate struct {
	Enabled          *bool
	EarnPointsPer100 *int64
	PointValueCents  *int64
	MinRedeemPoints  *int64
	MaxRedeemPercent *int64
}

func (s *service) ListRules(ctx context.Context, businessID uuid.UUID) ([]Rule, error) {
	return s.repo.ListRules(ctx, businessID)
}

func (s *service) CreateRule(ctx context.Context, businessID uuid.UUID, input RuleInput) (*Rule, error) {
	rule := &Rule{
		BusinessID:   businessID,
		Name:         strings.TrimSpace(input.Name),
		Scope:        input.Scope,
		ProductID:    input.ProductID,
		Category:     strings.TrimSpace(input.Category),
		MinQuantity:  input.MinQuantity,
		DiscountType: input.DiscountType,
		Value:        input.Value,
		Priority:     input.Priority,
		Active:       true,
	}
	if err := s.validateRule(ctx, businessID, rule); err != nil {
		return nil, err
	}
	if err := s.repo.CreateRule(ctx, rule); err != nil {
		return nil, err
	}
	return rule, nil
}

func (s *service) UpdateRule(ctx context.Context, businessID, id uuid.UUID, input RuleUpdate) (*Rule, error) {
	rule, err := s.repo.FindRule(ctx, businessID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if input.Name != nil {
		rule.Name = strings.TrimSpace(*input.Name)
	}
	if input.Scope != nil {
		rule.Scope = *input.Scope
	}
	if input.ProductID != nil {
		rule.ProductID = input.ProductID
	}
	if input.Category != nil {
		rule.Category = strings.TrimSpace(*input.Category)
	}
	if input.MinQuantity != nil {
		rule.MinQuantity = *input.MinQuantity
	}
	if input.DiscountType != nil {
		rule.DiscountType = *input.DiscountType
	}
	if input.Value != nil {
		rule.Value = *input.Value
	}
	if input.Priority != nil {
		rule.Priority = *input.Priority
	}
	if input.Active != nil {
		rule.Active = *input.Active
	}
	switch rule.Scope {
	case ScopeProduct:
		rule.Category = ""
	case ScopeCategory:
		rule.ProductID = nil
	case ScopeAll:
		rule.ProductID = nil
		rule.Category = ""
	}
	if err := s.validateRule(ctx, businessID, rule); err != nil {
		return nil, err
	}
	if err := s.repo.SaveRule(ctx, rule); err != nil {
		return nil, err
	}
	return rule, nil
}

func (s *service) DeactivateRule(ctx context.Context, businessID, id uuid.UUID) (*Rule, error) {
	return s.UpdateRule(ctx, businessID, id, RuleUpdate{Active: boolPtr(false)})
}

func (s *service) validateRule(ctx context.Context, businessID uuid.UUID, rule *Rule) error {
	if rule.Name == "" || len(rule.Name) > 120 {
		return fmt.Errorf("%w: name must be 1 to 120 characters", ErrInvalidRule)
	}
	if !rule.Scope.Valid() {
		return fmt.Errorf("%w: scope must be all, product or category", ErrInvalidRule)
	}
	if !rule.DiscountType.Valid() {
		return fmt.Errorf("%w: discount_type must be percent or fixed", ErrInvalidRule)
	}
	if rule.MinQuantity < 1 {
		return fmt.Errorf("%w: min_quantity must be at least 1", ErrInvalidRule)
	}
	if rule.Value <= 0 {
		return fmt.Errorf("%w: value must be positive", ErrInvalidRule)
	}
	if rule.DiscountType == DiscountPercent && rule.Value > percentBase {
		return fmt.Errorf("%w: percent value cannot exceed 10000 basis points", ErrInvalidRule)
	}
	switch rule.Scope {
	case ScopeProduct:
		if rule.ProductID == nil {
			return fmt.Errorf("%w: product_id is required for product scope", ErrInvalidRule)
		}
		exists, err := s.repo.ProductExists(ctx, businessID, *rule.ProductID)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: product does not belong to this business", ErrInvalidRule)
		}
		rule.Category = ""
	case ScopeCategory:
		if rule.Category == "" || len(rule.Category) > 120 {
			return fmt.Errorf("%w: category must be 1 to 120 characters", ErrInvalidRule)
		}
		rule.ProductID = nil
	case ScopeAll:
		rule.ProductID = nil
		rule.Category = ""
	}
	return nil
}

func (s *service) ListPromoCodes(ctx context.Context, businessID uuid.UUID) ([]PromoCode, error) {
	return s.repo.ListPromoCodes(ctx, businessID)
}

func (s *service) CreatePromoCode(ctx context.Context, businessID uuid.UUID, input PromoInput) (*PromoCode, error) {
	promo := &PromoCode{
		BusinessID:   businessID,
		Code:         NormalizeCode(input.Code),
		Description:  strings.TrimSpace(input.Description),
		DiscountType: input.DiscountType,
		Value:        input.Value,
		MinSubtotal:  input.MinSubtotal,
		StartsAt:     input.StartsAt,
		EndsAt:       input.EndsAt,
		MaxUses:      input.MaxUses,
		Active:       true,
	}
	if err := s.validatePromo(promo); err != nil {
		return nil, err
	}
	if err := s.ensureCodeUnique(ctx, businessID, promo.Code, uuid.Nil); err != nil {
		return nil, err
	}
	if err := s.repo.CreatePromoCode(ctx, promo); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrPromoCodeExists
		}
		return nil, err
	}
	return promo, nil
}

func (s *service) UpdatePromoCode(ctx context.Context, businessID, id uuid.UUID, input PromoUpdate) (*PromoCode, error) {
	promo, err := s.repo.FindPromoCode(ctx, businessID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if input.Code != nil {
		promo.Code = NormalizeCode(*input.Code)
	}
	if input.Description != nil {
		promo.Description = strings.TrimSpace(*input.Description)
	}
	if input.DiscountType != nil {
		promo.DiscountType = *input.DiscountType
	}
	if input.Value != nil {
		promo.Value = *input.Value
	}
	if input.MinSubtotal != nil {
		promo.MinSubtotal = *input.MinSubtotal
	}
	if input.StartsAt.Set {
		promo.StartsAt = input.StartsAt.Value
	}
	if input.EndsAt.Set {
		promo.EndsAt = input.EndsAt.Value
	}
	if input.MaxUses != nil {
		promo.MaxUses = *input.MaxUses
	}
	if input.Active != nil {
		promo.Active = *input.Active
	}
	if err := s.validatePromo(promo); err != nil {
		return nil, err
	}
	if err := s.ensureCodeUnique(ctx, businessID, promo.Code, promo.ID); err != nil {
		return nil, err
	}
	if err := s.repo.SavePromoCode(ctx, promo); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, ErrPromoCodeExists
		}
		return nil, err
	}
	return promo, nil
}

func (s *service) DeactivatePromoCode(ctx context.Context, businessID, id uuid.UUID) (*PromoCode, error) {
	return s.UpdatePromoCode(ctx, businessID, id, PromoUpdate{Active: boolPtr(false)})
}

func (s *service) validatePromo(promo *PromoCode) error {
	if !promoCodes.MatchString(promo.Code) {
		return fmt.Errorf("%w: code must be 3 to 32 characters using letters, digits, _ or -", ErrInvalidPromoCode)
	}
	if len(promo.Description) > 240 {
		return fmt.Errorf("%w: description cannot exceed 240 characters", ErrInvalidPromoCode)
	}
	if !promo.DiscountType.Valid() {
		return fmt.Errorf("%w: discount_type must be percent or fixed", ErrInvalidPromoCode)
	}
	if promo.Value <= 0 {
		return fmt.Errorf("%w: value must be positive", ErrInvalidPromoCode)
	}
	if promo.DiscountType == DiscountPercent && promo.Value > percentBase {
		return fmt.Errorf("%w: percent value cannot exceed 10000 basis points", ErrInvalidPromoCode)
	}
	if promo.MinSubtotal < 0 {
		return fmt.Errorf("%w: min_subtotal cannot be negative", ErrInvalidPromoCode)
	}
	if promo.MaxUses < 0 {
		return fmt.Errorf("%w: max_uses cannot be negative", ErrInvalidPromoCode)
	}
	if promo.MaxUses > 0 && promo.UsedCount > promo.MaxUses {
		return fmt.Errorf("%w: max_uses cannot be below the usage count", ErrInvalidPromoCode)
	}
	if promo.StartsAt != nil && promo.EndsAt != nil && !promo.EndsAt.After(*promo.StartsAt) {
		return fmt.Errorf("%w: ends_at must be after starts_at", ErrInvalidPromoCode)
	}
	return nil
}

func (s *service) ensureCodeUnique(ctx context.Context, businessID uuid.UUID, code string, excludeID uuid.UUID) error {
	existing, err := s.repo.FindPromoByCode(ctx, businessID, code)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	if existing.ID != excludeID {
		return ErrPromoCodeExists
	}
	return nil
}

func (s *service) GetLoyaltySettings(ctx context.Context, businessID uuid.UUID) (LoyaltySettings, error) {
	return s.repo.GetLoyaltySettings(ctx, businessID)
}

func (s *service) UpdateLoyaltySettings(ctx context.Context, businessID uuid.UUID, input LoyaltySettingsUpdate) (*LoyaltySettings, error) {
	settings, err := s.repo.GetLoyaltySettings(ctx, businessID)
	if err != nil {
		return nil, err
	}
	if settings.BusinessID == uuid.Nil {
		settings = DefaultLoyaltySettings(businessID)
	}
	if input.Enabled != nil {
		settings.Enabled = *input.Enabled
	}
	if input.EarnPointsPer100 != nil {
		settings.EarnPointsPer100 = *input.EarnPointsPer100
	}
	if input.PointValueCents != nil {
		settings.PointValueCents = *input.PointValueCents
	}
	if input.MinRedeemPoints != nil {
		settings.MinRedeemPoints = *input.MinRedeemPoints
	}
	if input.MaxRedeemPercent != nil {
		settings.MaxRedeemPercent = *input.MaxRedeemPercent
	}
	if settings.EarnPointsPer100 < 0 {
		return nil, fmt.Errorf("%w: earn_points_per_100 cannot be negative", ErrInvalidLoyaltySettings)
	}
	if settings.PointValueCents <= 0 {
		return nil, fmt.Errorf("%w: point_value_cents must be positive", ErrInvalidLoyaltySettings)
	}
	if settings.MinRedeemPoints < 0 {
		return nil, fmt.Errorf("%w: min_redeem_points cannot be negative", ErrInvalidLoyaltySettings)
	}
	if settings.MaxRedeemPercent < 0 || settings.MaxRedeemPercent > 100 {
		return nil, fmt.Errorf("%w: max_redeem_percent must be between 0 and 100", ErrInvalidLoyaltySettings)
	}
	if err := s.repo.SaveLoyaltySettings(ctx, &settings); err != nil {
		return nil, err
	}
	return &settings, nil
}

// Quote loads configuration and evaluates the discount engine. Validation
// problems are returned in Quote.Messages; only infrastructure errors fail.
func (s *service) Quote(ctx context.Context, input QuoteInput) (Quote, error) {
	if input.Now.IsZero() {
		input.Now = time.Now().UTC()
	}
	input.PromoCode = NormalizeCode(input.PromoCode)

	loaded, err := s.repo.LoadQuoteContext(ctx, input.BusinessID, input.PromoCode, input.CustomerID)
	if err != nil {
		return Quote{}, err
	}
	return Evaluate(input, loaded), nil
}

func (s *service) CommitTx(tx *gorm.DB, input *CommitInput) error {
	return s.repo.CommitTx(tx, input)
}

func boolPtr(value bool) *bool { return &value }
