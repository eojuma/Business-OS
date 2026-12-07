package reports

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type DailySalesSummary struct {
	Date         time.Time `json:"date"`
	TotalRevenue int64     `json:"total_revenue"` // cents
	SaleCount    int64     `json:"sale_count"`
}

type Repository interface {
	DailySalesSummaries(businessID uuid.UUID, from, to time.Time) ([]DailySalesSummary, error)
}

type repository struct {
	db *gorm.DB
}

// NewRepository creates a new reports repository with the given database.
func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

// DailySalesSummaries returns daily sales summaries for the given business and
// date range, net of completed customer returns on the day the return was made.
func (r *repository) DailySalesSummaries(businessID uuid.UUID, from, to time.Time) ([]DailySalesSummary, error) {
	var results []DailySalesSummary

	err := r.db.Raw(`
		SELECT date, SUM(revenue) AS total_revenue, SUM(sale_count) AS sale_count
		FROM (
			SELECT DATE(created_at) AS date, total_amount AS revenue, 1 AS sale_count
			FROM sales
			WHERE business_id = ? AND created_at BETWEEN ? AND ?
			UNION ALL
			SELECT DATE(created_at) AS date, -refund_amount AS revenue, 0 AS sale_count
			FROM sale_returns
			WHERE business_id = ? AND status = 'completed' AND created_at BETWEEN ? AND ?
		) daily
		GROUP BY date
		ORDER BY date DESC
	`, businessID, from, to, businessID, from, to).Scan(&results).Error

	if err != nil {
		return nil, err
	}
	return results, nil
}
