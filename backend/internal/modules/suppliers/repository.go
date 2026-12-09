package suppliers

import (
	"context"
	"database/sql"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	Create(*Supplier) error
	FindByID(id, businessID uuid.UUID) (*Supplier, error)
	List(businessID uuid.UUID, includeArchived bool) ([]Supplier, error)
	ListPaginated(businessID uuid.UUID, page, limit int, search string, includeArchived bool) ([]Supplier, int64, error)
	GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) ([]AgingSupplier, error)
	GetScorecardData(ctx context.Context, businessID, supplierID uuid.UUID, from, to time.Time) (*ScorecardData, error)
	UpdateQuality(id, businessID uuid.UUID, rating *int, note string) (*Supplier, error)
	Update(*Supplier) error
	Delete(id, businessID uuid.UUID) error
	Restore(id, businessID uuid.UUID) error
	RecordPayment(id, businessID uuid.UUID, payment *Payment) (*Supplier, error)
	ListPayments(id, businessID uuid.UUID) ([]Payment, error)
	AddOutstandingTx(tx *gorm.DB, id, businessID uuid.UUID, amount int64) error
	SetPaymentDueDateTx(tx *gorm.DB, id, businessID uuid.UUID, receivedAt time.Time) (*time.Time, error)
}

type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) Create(s *Supplier) error { return r.db.Create(s).Error }

func (r *repository) FindByID(id, businessID uuid.UUID) (*Supplier, error) {
	var supplier Supplier
	err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&supplier).Error
	return &supplier, err
}

func (r *repository) List(businessID uuid.UUID, includeArchived bool) ([]Supplier, error) {
	var suppliers []Supplier
	query := r.db
	if includeArchived {
		query = query.Unscoped()
	}
	err := query.Where("business_id = ?", businessID).Order("name asc").Find(&suppliers).Error
	return suppliers, err
}

// GetAging reads all buckets in one snapshot. Explicit UTC date arithmetic
// keeps calendar-day boundaries independent of the connection's time zone.
func (r *repository) GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) ([]AgingSupplier, error) {
	var rows []AgingSupplier
	err := r.db.WithContext(ctx).Raw(`
		SELECT id, name, outstanding_balance, due_date, days_overdue,
			CASE
				WHEN days_overdue = 0 THEN 'current'
				WHEN days_overdue <= 30 THEN 'days_1_30'
				WHEN days_overdue <= 60 THEN 'days_31_60'
				WHEN days_overdue <= 90 THEN 'days_61_90'
				ELSE 'days_90_plus'
			END AS bucket
		FROM (
			SELECT id, name, outstanding_balance, due_date,
				CASE WHEN due_date IS NULL THEN 0 ELSE
					GREATEST(0, (?::timestamptz AT TIME ZONE 'UTC')::date
						- (due_date AT TIME ZONE 'UTC')::date)
				END AS days_overdue
			FROM suppliers
			WHERE business_id = ? AND deleted_at IS NULL AND outstanding_balance > 0
		) AS aged
		ORDER BY name, id`, asOf.UTC(), businessID).Scan(&rows).Error
	return rows, err
}

// GetScorecardData reads every scorecard aggregate from one consistent
// snapshot. Dates are bucketed in UTC so results do not depend on the database
// session time zone.
func (r *repository) GetScorecardData(ctx context.Context, businessID, supplierID uuid.UUID, from, to time.Time) (*ScorecardData, error) {
	data := &ScorecardData{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`
			SELECT
				COUNT(*) AS evaluated,
				COUNT(*) FILTER (
					WHERE (received_at AT TIME ZONE 'UTC')::date
						<= (expected_at AT TIME ZONE 'UTC')::date
				) AS on_time,
				COUNT(*) FILTER (
					WHERE (received_at AT TIME ZONE 'UTC')::date
						> (expected_at AT TIME ZONE 'UTC')::date
				) AS late,
				COALESCE(SUM(GREATEST(0,
					((received_at AT TIME ZONE 'UTC')::date
						- (expected_at AT TIME ZONE 'UTC')::date)
				)), 0) AS days_late
			FROM purchases
			WHERE business_id = ? AND supplier_id = ?
				AND status = 'received'
				AND expected_at IS NOT NULL
				AND received_at IS NOT NULL
				AND received_at >= ? AND received_at < ?`,
			businessID, supplierID, from, to,
		).Scan(&data.Delivery).Error; err != nil {
			return err
		}

		if err := tx.Raw(`
			SELECT COUNT(*)
			FROM purchases
			WHERE business_id = ? AND supplier_id = ?
				AND status <> 'received'
				AND expected_at IS NOT NULL
				AND (expected_at AT TIME ZONE 'UTC')::date
					< (? AT TIME ZONE 'UTC')::date`,
			businessID, supplierID, to,
		).Row().Scan(&data.Delivery.Pending); err != nil {
			return err
		}

		if err := tx.Raw(`
			SELECT li.product_id, p.name AS product_name,
				CASE WHEN li.net_unit_cost > 0 THEN li.net_unit_cost ELSE li.unit_cost END AS unit_cost,
				li.received_qty AS quantity,
				pu.created_at AS purchased_at
			FROM purchase_line_items li
			JOIN purchases pu ON pu.id = li.purchase_id
			JOIN products p ON p.id = li.product_id
			WHERE pu.business_id = ? AND pu.supplier_id = ?
				AND pu.created_at >= ? AND pu.created_at < ?
				AND li.received_qty > 0
			ORDER BY p.name, pu.created_at, li.created_at, li.id`,
			businessID, supplierID, from, to,
		).Scan(&data.PriceLines).Error; err != nil {
			return err
		}

		if err := tx.Raw(`
			SELECT
				COALESCE(SUM(li.quantity), 0) AS ordered_units,
				COALESCE(SUM(li.discrepancy_qty), 0) AS rejected_units
			FROM purchase_line_items li
			JOIN purchases pu ON pu.id = li.purchase_id
			WHERE pu.business_id = ? AND pu.supplier_id = ?
				AND pu.status = 'received'
				AND pu.received_at >= ? AND pu.received_at < ?`,
			businessID, supplierID, from, to,
		).Scan(&data.Quality).Error; err != nil {
			return err
		}

		if err := tx.Raw(`
			SELECT date_trunc('month', received_at AT TIME ZONE 'UTC')::date AS month,
				COUNT(*) AS delivered,
				COUNT(*) FILTER (
					WHERE (received_at AT TIME ZONE 'UTC')::date
						<= (expected_at AT TIME ZONE 'UTC')::date
				) AS on_time
			FROM purchases
			WHERE business_id = ? AND supplier_id = ?
				AND status = 'received'
				AND expected_at IS NOT NULL
				AND received_at >= ? AND received_at < ?
			GROUP BY 1
			ORDER BY 1`,
			businessID, supplierID, from, to,
		).Scan(&data.DeliveryTrends).Error; err != nil {
			return err
		}

		return tx.Raw(`
			SELECT date_trunc('month', pu.received_at AT TIME ZONE 'UTC')::date AS month,
				COALESCE(SUM(li.quantity), 0) AS ordered_units,
				COALESCE(SUM(li.discrepancy_qty), 0) AS rejected_units
			FROM purchase_line_items li
			JOIN purchases pu ON pu.id = li.purchase_id
			WHERE pu.business_id = ? AND pu.supplier_id = ?
				AND pu.status = 'received'
				AND pu.received_at >= ? AND pu.received_at < ?
			GROUP BY 1
			ORDER BY 1`,
			businessID, supplierID, from, to,
		).Scan(&data.QualityTrends).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (r *repository) UpdateQuality(id, businessID uuid.UUID, rating *int, note string) (*Supplier, error) {
	result := r.db.Model(&Supplier{}).
		Where("id = ? AND business_id = ?", id, businessID).
		Updates(map[string]interface{}{
			"quality_rating": rating,
			"quality_note":   strings.TrimSpace(note),
		})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrSupplierNotFound
	}
	return r.FindByID(id, businessID)
}

// paginatedOffset converts a page and page size into a SQL offset. It reports
// false for invalid values or when the multiplication would overflow (checked
// before multiplying, since a wrapped result can also be zero or positive).
func paginatedOffset(page, limit int) (int, bool) {
	if page < 1 || limit < 1 || page-1 > math.MaxInt/limit {
		return 0, false
	}
	return (page - 1) * limit, true
}

// escapeLike makes user input literal inside a LIKE pattern so "%" and "_"
// match themselves instead of acting as wildcards.
func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func (r *repository) ListPaginated(businessID uuid.UUID, page, limit int, search string, includeArchived bool) ([]Supplier, int64, error) {
	var suppliers []Supplier
	var total int64

	// Count and page must come from the same snapshot, otherwise concurrent
	// writes can make meta.total disagree with the returned rows.
	err := r.db.Transaction(func(tx *gorm.DB) error {
		query := tx
		if includeArchived {
			query = query.Unscoped()
		}
		query = query.Model(&Supplier{}).Where("business_id = ?", businessID)
		if search != "" {
			term := "%" + escapeLike(strings.ToLower(search)) + "%"
			query = query.Where(
				`LOWER(name) LIKE ? ESCAPE '\' OR LOWER(phone) LIKE ? ESCAPE '\' OR LOWER(email) LIKE ? ESCAPE '\'`,
				term, term, term,
			)
		}

		if err := query.Count(&total).Error; err != nil {
			return err
		}

		offset, ok := paginatedOffset(page, limit)
		if !ok {
			suppliers = []Supplier{}
			return nil
		}

		query = query.Offset(offset).Limit(limit).Order("name asc, id asc")
		return query.Find(&suppliers).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	return suppliers, total, nil
}

func (r *repository) Update(s *Supplier) error {
	// Update only the editable columns so an in-flight update cannot upsert over
	// an archive. GORM adds `deleted_at IS NULL` for models with gorm.DeletedAt.
	result := r.db.Model(&Supplier{}).
		Where("id = ? AND business_id = ?", s.ID, s.BusinessID).
		Updates(map[string]interface{}{
			"name":          s.Name,
			"phone":         s.Phone,
			"email":         s.Email,
			"address":       s.Address,
			"payment_terms": s.PaymentTerms,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplierNotFound
	}
	return nil
}

func (r *repository) Delete(id, businessID uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var supplier Supplier
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND business_id = ?", id, businessID).First(&supplier).Error; err != nil {
			return err
		}

		var purchaseCount int64
		if err := tx.Table("purchases").
			Where("supplier_id = ? AND business_id = ?", id, businessID).
			Count(&purchaseCount).Error; err != nil {
			return err
		}
		if purchaseCount > 0 {
			return ErrSupplierHasPurchases
		}

		return tx.Where("id = ? AND business_id = ?", id, businessID).Delete(&Supplier{}).Error
	})
}

func (r *repository) Restore(id, businessID uuid.UUID) error {
	result := r.db.Unscoped().Model(&Supplier{}).
		Where("id = ? AND business_id = ?", id, businessID).
		Update("deleted_at", nil)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplierNotFound
	}
	return nil
}

func (r *repository) RecordPayment(id, businessID uuid.UUID, payment *Payment) (*Supplier, error) {
	var supplier Supplier
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND business_id = ?", id, businessID).First(&supplier).Error; err != nil {
			return err
		}
		if payment.Amount > supplier.OutstandingBalance {
			return ErrPaymentExceedsBalance
		}
		supplier.OutstandingBalance -= payment.Amount
		payment.BusinessID, payment.SupplierID = businessID, id
		if err := tx.Save(&supplier).Error; err != nil {
			return err
		}
		return tx.Create(payment).Error
	})
	return &supplier, err
}

func (r *repository) ListPayments(id, businessID uuid.UUID) ([]Payment, error) {
	var payments []Payment
	err := r.db.Where("supplier_id = ? AND business_id = ?", id, businessID).Order("created_at desc").Find(&payments).Error
	return payments, err
}

func (r *repository) AddOutstandingTx(tx *gorm.DB, id, businessID uuid.UUID, amount int64) error {
	result := tx.Model(&Supplier{}).Where("id = ? AND business_id = ?", id, businessID).
		UpdateColumn("outstanding_balance", gorm.Expr("outstanding_balance + ?", amount))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSupplierNotFound
	}
	return nil
}

func (r *repository) SetPaymentDueDateTx(tx *gorm.DB, id, businessID uuid.UUID, receivedAt time.Time) (*time.Time, error) {
	var supplier Supplier
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND business_id = ?", id, businessID).First(&supplier).Error; err != nil {
		return nil, err
	}
	dueDate, err := DueDateFrom(receivedAt, supplier.PaymentTerms)
	if err != nil {
		return nil, err
	}
	// Concurrent receipts can commit out of order; under the row lock, only
	// replace the supplier's due date when this receipt is the latest one.
	if supplier.LastReceivedAt != nil && !receivedAt.After(*supplier.LastReceivedAt) {
		return &dueDate, nil
	}
	result := tx.Model(&Supplier{}).Where("id = ? AND business_id = ?", id, businessID).
		Updates(map[string]interface{}{"due_date": dueDate, "last_received_at": receivedAt})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrSupplierNotFound
	}
	return &dueDate, nil
}
