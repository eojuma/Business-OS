package analytics

import (
	"sort"
	"time"

	"github.com/businessos/backend/internal/shared/salesmetrics"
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
	snapshot, err := salesmetrics.Load(r.db, id, from, to, locationID)
	if err != nil {
		return nil, err
	}
	out := Overview{
		Revenue:   snapshot.BusinessRevenue,
		SaleCount: snapshot.SalesCount,
	}
	var cost int64
	for _, metric := range snapshot.ByProduct {
		out.UnitsSold += metric.Quantity
		cost += metric.Cost
	}
	out.Profit = out.Revenue - cost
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
	snapshot, err := salesmetrics.Load(r.db, id, from, to, locationID)
	if err != nil {
		return nil, err
	}
	out := make([]ProductPerformance, 0, len(snapshot.ByProduct))
	for _, metric := range snapshot.ByProduct {
		out = append(out, ProductPerformance{
			ProductID:    metric.ProductID,
			ProductName:  metric.ProductName,
			QuantitySold: metric.Quantity,
			Revenue:      metric.Revenue,
			Profit:       metric.Profit(),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Profit != out[j].Profit {
			return out[i].Profit > out[j].Profit
		}
		if out[i].ProductName != out[j].ProductName {
			return out[i].ProductName < out[j].ProductName
		}
		return out[i].ProductID.String() < out[j].ProductID.String()
	})
	if limit >= 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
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
