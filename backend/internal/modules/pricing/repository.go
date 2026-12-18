package pricing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrPromoExhausted is returned when a promo's last use was taken by
	// another sale between quoting and committing.
	ErrPromoExhausted = errors.New("promo code has reached its usage limit")
	// ErrInsufficientLoyaltyPoints is returned when a balance changed between
	// quoting and committing.
	ErrInsufficientLoyaltyPoints = errors.New("the customer does not have enough loyalty points")
)

// CommitInput describes the side effects priced into a completed sale.
type CommitInput struct {
	BusinessID            uuid.UUID
	CustomerID            *uuid.UUID
	SaleID                uuid.UUID
	PromoID               *uuid.UUID
	PromoCode             string
	LoyaltyPointsRedeemed int64
	LoyaltyPointsEarned   int64
	TotalAmount           int64
	// ComputeEarn derives earning from the business loyalty settings inside
	// the transaction. Quotation conversion uses it because the quotation
	// was priced without loyalty accrual.
	ComputeEarn bool
}

// Repository persists pricing configuration and loyalty state.
type Repository interface {
	ListRules(ctx context.Context, businessID uuid.UUID) ([]Rule, error)
	FindRule(ctx context.Context, businessID, id uuid.UUID) (*Rule, error)
	CreateRule(ctx context.Context, rule *Rule) error
	SaveRule(ctx context.Context, rule *Rule) error

	ListPromoCodes(ctx context.Context, businessID uuid.UUID) ([]PromoCode, error)
	FindPromoCode(ctx context.Context, businessID, id uuid.UUID) (*PromoCode, error)
	FindPromoByCode(ctx context.Context, businessID uuid.UUID, code string) (*PromoCode, error)
	CreatePromoCode(ctx context.Context, promo *PromoCode) error
	SavePromoCode(ctx context.Context, promo *PromoCode) error

	GetLoyaltySettings(ctx context.Context, businessID uuid.UUID) (LoyaltySettings, error)
	SaveLoyaltySettings(ctx context.Context, settings *LoyaltySettings) error

	LoadQuoteContext(ctx context.Context, businessID uuid.UUID, promoCode string, customerID *uuid.UUID) (Context, error)
	CommitTx(tx *gorm.DB, input *CommitInput) error
	ProductExists(ctx context.Context, businessID, productID uuid.UUID) (bool, error)
}

type repository struct {
	db *gorm.DB
}

// NewRepository creates a pricing repository.
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) ListRules(ctx context.Context, businessID uuid.UUID) ([]Rule, error) {
	rules := make([]Rule, 0)
	err := r.db.WithContext(ctx).
		Where("business_id = ?", businessID).
		Order("priority DESC, name ASC, id ASC").
		Find(&rules).Error
	return rules, err
}

func (r *repository) FindRule(ctx context.Context, businessID, id uuid.UUID) (*Rule, error) {
	var rule Rule
	err := r.db.WithContext(ctx).
		Where("id = ? AND business_id = ?", id, businessID).
		First(&rule).Error
	if err != nil {
		return nil, err
	}
	return &rule, nil
}

func (r *repository) CreateRule(ctx context.Context, rule *Rule) error {
	return r.db.WithContext(ctx).Create(rule).Error
}

func (r *repository) SaveRule(ctx context.Context, rule *Rule) error {
	rule.UpdatedAt = time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&Rule{}).
		Where("id = ? AND business_id = ?", rule.ID, rule.BusinessID).
		Select("*").
		Omit("id", "business_id", "created_at").
		Updates(rule).Error
}

func (r *repository) ListPromoCodes(ctx context.Context, businessID uuid.UUID) ([]PromoCode, error) {
	promos := make([]PromoCode, 0)
	err := r.db.WithContext(ctx).
		Where("business_id = ?", businessID).
		Order("created_at DESC, id ASC").
		Find(&promos).Error
	return promos, err
}

func (r *repository) FindPromoCode(ctx context.Context, businessID, id uuid.UUID) (*PromoCode, error) {
	var promo PromoCode
	err := r.db.WithContext(ctx).
		Where("id = ? AND business_id = ?", id, businessID).
		First(&promo).Error
	if err != nil {
		return nil, err
	}
	return &promo, nil
}

func (r *repository) FindPromoByCode(ctx context.Context, businessID uuid.UUID, code string) (*PromoCode, error) {
	var promo PromoCode
	err := r.db.WithContext(ctx).
		Where("business_id = ? AND lower(code) = lower(?)", businessID, NormalizeCode(code)).
		First(&promo).Error
	if err != nil {
		return nil, err
	}
	return &promo, nil
}

func (r *repository) CreatePromoCode(ctx context.Context, promo *PromoCode) error {
	return r.db.WithContext(ctx).Create(promo).Error
}

func (r *repository) SavePromoCode(ctx context.Context, promo *PromoCode) error {
	promo.UpdatedAt = time.Now().UTC()
	return r.db.WithContext(ctx).
		Model(&PromoCode{}).
		Where("id = ? AND business_id = ?", promo.ID, promo.BusinessID).
		Select("*").
		Omit("id", "business_id", "created_at").
		Updates(promo).Error
}

func (r *repository) GetLoyaltySettings(ctx context.Context, businessID uuid.UUID) (LoyaltySettings, error) {
	var settings LoyaltySettings
	err := r.db.WithContext(ctx).
		Where("business_id = ?", businessID).
		First(&settings).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultLoyaltySettings(businessID), nil
	}
	if err != nil {
		return LoyaltySettings{}, err
	}
	return settings, nil
}

func (r *repository) SaveLoyaltySettings(ctx context.Context, settings *LoyaltySettings) error {
	settings.UpdatedAt = time.Now().UTC()
	return r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "business_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"enabled", "earn_points_per_100", "point_value_cents",
				"min_redeem_points", "max_redeem_percent", "updated_at",
			}),
		}).
		Create(settings).Error
}

func (r *repository) LoadQuoteContext(ctx context.Context, businessID uuid.UUID, promoCode string, customerID *uuid.UUID) (Context, error) {
	loaded := Context{Loyalty: DefaultLoyaltySettings(businessID)}

	rules := make([]Rule, 0)
	if err := r.db.WithContext(ctx).
		Where("business_id = ? AND active = ?", businessID, true).
		Find(&rules).Error; err != nil {
		return Context{}, err
	}
	loaded.Rules = rules

	code := NormalizeCode(promoCode)
	if code != "" {
		promo, err := r.FindPromoByCode(ctx, businessID, code)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return Context{}, err
		}
		if err == nil {
			loaded.Promo = promo
		}
	}

	settings, err := r.GetLoyaltySettings(ctx, businessID)
	if err != nil {
		return Context{}, err
	}
	loaded.Loyalty = settings

	if customerID != nil {
		var account LoyaltyAccount
		err := r.db.WithContext(ctx).
			Where("business_id = ? AND customer_id = ?", businessID, *customerID).
			First(&account).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return Context{}, err
		}
		if err == nil {
			loaded.PointsBalance = account.PointsBalance
		}
	}

	return loaded, nil
}

// CommitTx applies promo usage and loyalty point movements inside the sale
// transaction. Conditional updates make the last-use and balance checks atomic.
func (r *repository) ProductExists(ctx context.Context, businessID, productID uuid.UUID) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Table("products").
		Where("id = ? AND business_id = ?", productID, businessID).
		Count(&count).Error
	return count > 0, err
}

func (r *repository) CommitTx(tx *gorm.DB, input *CommitInput) error {
	if input.PromoID != nil {
		result := tx.Exec(`
			UPDATE promo_codes
			SET used_count = used_count + 1, updated_at = NOW()
			WHERE id = ? AND business_id = ? AND active = TRUE
				AND (starts_at IS NULL OR starts_at <= NOW())
				AND (ends_at IS NULL OR NOW() < ends_at)
				AND (max_uses = 0 OR used_count < max_uses)`,
			*input.PromoID, input.BusinessID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrPromoExhausted
		}
	}

	if input.CustomerID == nil {
		return nil
	}

	if input.ComputeEarn {
		earned, err := earnInTx(tx, input.BusinessID, input.TotalAmount)
		if err != nil {
			return err
		}
		input.LoyaltyPointsEarned = earned
		if err := tx.Table("sales").
			Where("id = ? AND business_id = ?", input.SaleID, input.BusinessID).
			Update("loyalty_points_earned", earned).Error; err != nil {
			return err
		}
	}

	if input.LoyaltyPointsRedeemed > 0 {
		if err := tx.Exec(`
			INSERT INTO loyalty_accounts (business_id, customer_id, points_balance)
			VALUES (?, ?, 0)
			ON CONFLICT (business_id, customer_id) DO NOTHING`,
			input.BusinessID, *input.CustomerID).Error; err != nil {
			return err
		}

		var balance struct {
			PointsBalance int64
		}
		result := tx.Raw(`
			UPDATE loyalty_accounts
			SET points_balance = points_balance - ?, updated_at = NOW()
			WHERE business_id = ? AND customer_id = ? AND points_balance >= ?
			RETURNING points_balance`,
			input.LoyaltyPointsRedeemed, input.BusinessID, *input.CustomerID, input.LoyaltyPointsRedeemed).
			Scan(&balance)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrInsufficientLoyaltyPoints
		}

		if err := insertLedger(tx, input, "redeem", -input.LoyaltyPointsRedeemed, balance.PointsBalance, "Redeemed on sale"); err != nil {
			return err
		}
	}

	if input.LoyaltyPointsEarned > 0 {
		var balance struct {
			PointsBalance int64
		}
		err := tx.Raw(`
			INSERT INTO loyalty_accounts (business_id, customer_id, points_balance)
			VALUES (?, ?, ?)
			ON CONFLICT (business_id, customer_id) DO UPDATE
			SET points_balance = loyalty_accounts.points_balance + EXCLUDED.points_balance,
				updated_at = NOW()
			RETURNING points_balance`,
			input.BusinessID, *input.CustomerID, input.LoyaltyPointsEarned).
			Scan(&balance).Error
		if err != nil {
			return err
		}
		if err := insertLedger(tx, input, "earn", input.LoyaltyPointsEarned, balance.PointsBalance, "Earned on sale"); err != nil {
			return err
		}
	}

	return nil
}

func earnInTx(tx *gorm.DB, businessID uuid.UUID, total int64) (int64, error) {
	var settings LoyaltySettings
	err := tx.Where("business_id = ?", businessID).First(&settings).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, nil
	}
	return earnedPoints(total, settings.EarnPointsPer100), nil
}

func insertLedger(tx *gorm.DB, input *CommitInput, kind string, points, balanceAfter int64, note string) error {
	var saleID *uuid.UUID
	if input.SaleID != uuid.Nil {
		id := input.SaleID
		saleID = &id
	}
	return tx.Create(&LoyaltyTransaction{
		BusinessID:   input.BusinessID,
		CustomerID:   *input.CustomerID,
		SaleID:       saleID,
		Kind:         kind,
		Points:       points,
		BalanceAfter: balanceAfter,
		Note:         note,
	}).Error
}

// Compile-time check that the interface is satisfied.
var _ Repository = (*repository)(nil)
