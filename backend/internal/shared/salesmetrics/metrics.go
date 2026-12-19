// Package salesmetrics computes the net revenue basis shared by analytics and
// sales targets. A period is half-open: from <= created_at < to.
package salesmetrics

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ProductMetric is the net contribution of one product over a period.
type ProductMetric struct {
	ProductID   uuid.UUID
	ProductName string
	Category    string
	Quantity    int64
	Revenue     int64
	Cost        int64
}

// Profit is net revenue minus product cost.
func (m ProductMetric) Profit() int64 {
	return m.Revenue - m.Cost
}

// Snapshot holds business, product and category revenue for one period.
type Snapshot struct {
	BusinessRevenue int64
	SalesCount      int64
	ByProduct       map[uuid.UUID]ProductMetric
	ByCategory      map[string]int64
}

// NormalizeCategory makes category keys match regardless of surrounding
// whitespace or letter case.
func NormalizeCategory(category string) string {
	return strings.ToLower(strings.TrimSpace(category))
}

// Load computes net revenue for a business over [from, to). Completed
// cash/credit sales are included; quotations are excluded. Completed returns
// created in the period reduce revenue. Sale-level discounts are allocated
// across lines in proportion to line subtotal, with the final cent assigned
// to the last line so the allocated total matches the sale total exactly.
func Load(db *gorm.DB, businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (Snapshot, error) {
	out := Snapshot{
		ByProduct:  make(map[uuid.UUID]ProductMetric),
		ByCategory: make(map[string]int64),
	}

	salesFilter := " AND location_id = ?"
	salesArgs := []any{businessID, from, to}
	if locationID != nil {
		salesArgs = append(salesArgs, *locationID)
	} else {
		salesFilter = ""
	}
	var salesRow struct {
		Revenue   int64
		SaleCount int64
	}
	if err := db.Raw(`
		SELECT COALESCE(SUM(total_amount), 0) AS revenue, COUNT(*) AS sale_count
		FROM sales
		WHERE business_id = ? AND sale_type <> 'quotation'
		  AND created_at >= ? AND created_at < ?`+salesFilter,
		salesArgs...,
	).Scan(&salesRow).Error; err != nil {
		return Snapshot{}, err
	}

	returnsFilter := " AND location_id = ?"
	returnsArgs := []any{businessID, from, to}
	if locationID != nil {
		returnsArgs = append(returnsArgs, *locationID)
	} else {
		returnsFilter = ""
	}
	var returnedRefund int64
	if err := db.Raw(`
		SELECT COALESCE(SUM(refund_amount), 0)
		FROM sale_returns
		WHERE business_id = ? AND status = 'completed'
		  AND created_at >= ? AND created_at < ?`+returnsFilter,
		returnsArgs...,
	).Scan(&returnedRefund).Error; err != nil {
		return Snapshot{}, err
	}

	salesLocation := " AND s.location_id = ?"
	returnsLocation := " AND r.location_id = ?"
	lineArgs := []any{businessID, from, to}
	if locationID != nil {
		lineArgs = append(lineArgs, *locationID)
	} else {
		salesLocation = ""
		returnsLocation = ""
	}
	lineArgs = append(lineArgs, businessID, from, to)
	if locationID != nil {
		lineArgs = append(lineArgs, *locationID)
	}

	var rows []struct {
		ProductID   uuid.UUID
		ProductName string
		Category    string
		Quantity    int64
		Revenue     int64
		Cost        int64
	}
	if err := db.Raw(`
		WITH sale_lines AS (
			SELECT li.sale_id,
			       li.product_id,
			       p.name AS product_name,
			       p.category,
			       li.quantity,
			       li.unit_cost,
			       li.subtotal,
			       s.total_amount,
			       SUM(li.subtotal) OVER (PARTITION BY li.sale_id) AS sale_subtotal,
			       COALESCE(SUM(li.subtotal) OVER (
			           PARTITION BY li.sale_id
			           ORDER BY li.created_at, li.id
			           ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING
			       ), 0) AS previous_subtotal
			FROM sale_line_items li
			JOIN sales s ON s.id = li.sale_id
			JOIN products p ON p.id = li.product_id AND p.business_id = s.business_id
			WHERE s.business_id = ? AND s.sale_type <> 'quotation'
			  AND s.created_at >= ? AND s.created_at < ?`+salesLocation+`
		),
		allocated AS (
			SELECT product_id, product_name, category, quantity, unit_cost,
			       CASE WHEN sale_subtotal > 0 THEN
			           FLOOR((total_amount::numeric * (previous_subtotal + subtotal)::numeric)
			               / sale_subtotal::numeric)::bigint
			           - FLOOR((total_amount::numeric * previous_subtotal::numeric)
			               / sale_subtotal::numeric)::bigint
			       ELSE 0 END AS revenue
			FROM sale_lines
		),
		movements AS (
			SELECT product_id, product_name, category, quantity, revenue,
			       quantity * unit_cost AS cost
			FROM allocated
			UNION ALL
			SELECT ri.product_id, p.name, p.category, -ri.quantity, -ri.net_amount,
			       -(ri.quantity * ri.unit_cost) AS cost
			FROM sale_return_items ri
			JOIN sale_returns r ON r.id = ri.return_id
			JOIN products p ON p.id = ri.product_id AND p.business_id = r.business_id
			WHERE r.business_id = ? AND r.status = 'completed'
			  AND r.created_at >= ? AND r.created_at < ?`+returnsLocation+`
		)
		SELECT product_id, product_name, category,
		       COALESCE(SUM(quantity), 0)::bigint AS quantity,
		       COALESCE(SUM(revenue), 0)::bigint AS revenue,
		       COALESCE(SUM(cost), 0)::bigint AS cost
		FROM movements
		GROUP BY product_id, product_name, category
	`, lineArgs...).Scan(&rows).Error; err != nil {
		return Snapshot{}, err
	}

	out.BusinessRevenue = salesRow.Revenue - returnedRefund
	out.SalesCount = salesRow.SaleCount
	for _, row := range rows {
		out.ByProduct[row.ProductID] = ProductMetric{
			ProductID:   row.ProductID,
			ProductName: row.ProductName,
			Category:    row.Category,
			Quantity:    row.Quantity,
			Revenue:     row.Revenue,
			Cost:        row.Cost,
		}
		key := NormalizeCategory(row.Category)
		out.ByCategory[key] += row.Revenue
	}
	return out, nil
}
