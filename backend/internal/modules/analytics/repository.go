package analytics

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Overview struct {
	Revenue        int64 `json:"revenue"`
	Profit         int64 `json:"profit"`
	SaleCount      int64 `json:"sale_count"`
	AverageSale    int64 `json:"average_sale"`
	UnitsSold      int64 `json:"units_sold"`
	CustomerCredit int64 `json:"customer_credit"`
	SupplierDebt   int64 `json:"supplier_debt"`
	LowStockCount  int64 `json:"low_stock_count"`
}
type ProductPerformance struct {
	ProductID    uuid.UUID `json:"product_id"`
	ProductName  string    `json:"product_name"`
	QuantitySold int64     `json:"quantity_sold"`
	Revenue      int64     `json:"revenue"`
	Profit       int64     `json:"profit"`
}
type SlowMovingProduct struct {
	ProductID      uuid.UUID  `json:"product_id"`
	ProductName    string     `json:"product_name"`
	QuantityOnHand int64      `json:"quantity_on_hand"`
	LastSoldAt     *time.Time `json:"last_sold_at,omitempty"`
	DaysSinceSale  *int64     `json:"days_since_sale,omitempty"`
}
type Repository interface {
	Overview(uuid.UUID, time.Time, time.Time, *uuid.UUID) (*Overview, error)
	TopProducts(uuid.UUID, time.Time, time.Time, int, *uuid.UUID) ([]ProductPerformance, error)
	SlowMoving(uuid.UUID, time.Time, *uuid.UUID) ([]SlowMovingProduct, error)
}
type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }
func (r *repository) Overview(id uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*Overview, error) {
	var out Overview
	locationClause := ""
	args := []any{id, from, to}
	if locationID != nil {
		locationClause = " AND location_id = ?"
		args = append(args, *locationID)
	}
	if err := r.db.Table("sales").Select("COALESCE(SUM(total_amount),0) revenue, COUNT(*) sale_count").Where("business_id = ? AND created_at BETWEEN ? AND ?"+locationClause, args...).Scan(&out).Error; err != nil {
		return nil, err
	}
	var costOfGoods int64
	costArgs := []any{id, from, to}
	costLocation := ""
	if locationID != nil {
		costLocation = " AND s.location_id = ?"
		costArgs = append(costArgs, *locationID)
	}
	if err := r.db.Table("sale_line_items li").Select("COALESCE(SUM(li.quantity),0) units_sold, COALESCE(SUM(li.quantity * li.unit_cost),0) cost_of_goods").Joins("JOIN sales s ON s.id = li.sale_id").Where("s.business_id = ? AND s.created_at BETWEEN ? AND ?"+costLocation, costArgs...).Row().Scan(&out.UnitsSold, &costOfGoods); err != nil {
		return nil, err
	}

	// Net completed customer returns out of revenue, units and cost.
	var returnedRefund, returnedUnits, returnedCost int64
	if err := r.db.Raw(`
		SELECT COALESCE(SUM(refund_amount),0)
		FROM sale_returns
		WHERE business_id = ? AND status = 'completed' AND created_at BETWEEN ? AND ?`+locationClause+`
	`, args...).Scan(&returnedRefund).Error; err != nil {
		return nil, err
	}
	if err := r.db.Raw(`
		SELECT COALESCE(SUM(ri.quantity),0), COALESCE(SUM(ri.quantity * ri.unit_cost),0)
		FROM sale_return_items ri
		JOIN sale_returns r ON r.id = ri.return_id
		WHERE r.business_id = ? AND r.status = 'completed' AND r.created_at BETWEEN ? AND ?`+locationClause+`
	`, args...).Row().Scan(&returnedUnits, &returnedCost); err != nil {
		return nil, err
	}
	out.Revenue -= returnedRefund
	out.UnitsSold -= returnedUnits
	out.Profit = out.Revenue - (costOfGoods - returnedCost)

	if out.SaleCount > 0 {
		out.AverageSale = out.Revenue / out.SaleCount
	}
	if err := r.db.Table("customers").Select("COALESCE(SUM(balance),0)").Where("business_id = ?", id).Scan(&out.CustomerCredit).Error; err != nil {
		return nil, err
	}
	if err := r.db.Table("suppliers").Select("COALESCE(SUM(outstanding_balance),0)").Where("business_id = ?", id).Scan(&out.SupplierDebt).Error; err != nil {
		return nil, err
	}
	lowQuery := r.db.Table("stock_levels").Where("business_id = ? AND quantity <= low_stock_threshold", id)
	if locationID != nil {
		lowQuery = lowQuery.Where("location_id = ?", *locationID)
	}
	if err := lowQuery.Count(&out.LowStockCount).Error; err != nil {
		return nil, err
	}
	return &out, nil
}
func (r *repository) TopProducts(id uuid.UUID, from, to time.Time, limit int, locationID *uuid.UUID) ([]ProductPerformance, error) {
	var out []ProductPerformance
	salesLocation, returnsLocation := "", ""
	args := []any{id, from, to, id, from, to, limit}
	if locationID != nil {
		salesLocation = " AND s.location_id = ?"
		returnsLocation = " AND r.location_id = ?"
		args = []any{id, from, to, *locationID, id, from, to, *locationID, limit}
	}
	err := r.db.Raw(`
		SELECT product_id, product_name,
		       SUM(quantity_sold) AS quantity_sold,
		       SUM(revenue) AS revenue,
		       SUM(profit) AS profit
		FROM (
			SELECT li.product_id AS product_id, p.name AS product_name,
			       li.quantity AS quantity_sold,
			       li.subtotal AS revenue,
			       li.subtotal - (li.quantity * li.unit_cost) AS profit
			FROM sale_line_items li
			JOIN sales s ON s.id = li.sale_id
			JOIN products p ON p.id = li.product_id
			WHERE s.business_id = ? AND s.created_at BETWEEN ? AND ?`+salesLocation+`
			UNION ALL
			SELECT ri.product_id, p.name,
			       -ri.quantity,
			       -ri.net_amount,
			       -(ri.net_amount - (ri.quantity * ri.unit_cost))
			FROM sale_return_items ri
			JOIN sale_returns r ON r.id = ri.return_id
			JOIN products p ON p.id = ri.product_id
			WHERE r.business_id = ? AND r.status = 'completed' AND r.created_at BETWEEN ? AND ?`+returnsLocation+`
		) t
		GROUP BY product_id, product_name
		ORDER BY profit DESC
		LIMIT ?
	`, args...).Scan(&out).Error
	return out, err
}
func (r *repository) SlowMoving(id uuid.UUID, cutoff time.Time, locationID *uuid.UUID) ([]SlowMovingProduct, error) {
	var out []SlowMovingProduct
	stockFilter, salesFilter := "", ""
	args := []any{}
	if locationID != nil {
		stockFilter = " AND sl.location_id = ?"
		salesFilter = " AND s.location_id = ?"
		args = append(args, *locationID, *locationID)
	}
	args = append(args, id, cutoff)
	err := r.db.Raw(`
		SELECT p.id product_id, p.name product_name,
		       COALESCE(SUM(sl.quantity),0) quantity_on_hand,
		       MAX(s.created_at) last_sold_at,
		       CASE WHEN MAX(s.created_at) IS NULL THEN NULL
		            ELSE EXTRACT(DAY FROM NOW() - MAX(s.created_at))::bigint END days_since_sale
		FROM products p
		LEFT JOIN stock_levels sl ON sl.product_id = p.id AND sl.business_id = p.business_id`+stockFilter+`
		LEFT JOIN sale_line_items li ON li.product_id = p.id
		LEFT JOIN sales s ON s.id = li.sale_id AND s.business_id = p.business_id`+salesFilter+`
		WHERE p.business_id = ?
		GROUP BY p.id, p.name
		HAVING MAX(s.created_at) IS NULL OR MAX(s.created_at) < ?
		ORDER BY last_sold_at asc NULLS FIRST`, args...).Scan(&out).Error
	return out, err
}
