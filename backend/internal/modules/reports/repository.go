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

type TaxRateSummary struct {
	TaxRateID *uuid.UUID `json:"tax_rate_id,omitempty"`
	TaxName   string     `json:"tax_name"`
	RateBps   int64      `json:"rate_bps"`
	TaxAmount int64      `json:"tax_amount"`
}

type TaxSummary struct {
	From           time.Time        `json:"from"`
	To             time.Time        `json:"to"`
	OutputTax      int64            `json:"output_tax"`
	InputTax       int64            `json:"input_tax"`
	WithholdingTax int64            `json:"withholding_tax"`
	NetVATPayable  int64            `json:"net_vat_payable"`
	OutputByRate   []TaxRateSummary `json:"output_by_rate"`
	InputByRate    []TaxRateSummary `json:"input_by_rate"`
}

type Repository interface {
	DailySalesSummaries(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) ([]DailySalesSummary, error)
	TaxSummary(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*TaxSummary, error)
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
func (r *repository) DailySalesSummaries(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) ([]DailySalesSummary, error) {
	var results []DailySalesSummary
	locationClause := ""
	args := []any{businessID, from, to}
	if locationID != nil {
		locationClause = " AND location_id = ?"
		args = append(args, *locationID)
	}
	args = append(args, businessID, from, to)
	if locationID != nil {
		args = append(args, *locationID)
	}
	err := r.db.Raw(`
		SELECT date, SUM(revenue) AS total_revenue, SUM(sale_count) AS sale_count
		FROM (
			SELECT DATE(created_at) AS date, total_amount AS revenue, 1 AS sale_count
			FROM sales
			WHERE business_id = ? AND created_at BETWEEN ? AND ?`+locationClause+`
			UNION ALL
			SELECT DATE(created_at) AS date, -refund_amount AS revenue, 0 AS sale_count
			FROM sale_returns
			WHERE business_id = ? AND status = 'completed' AND created_at BETWEEN ? AND ?`+locationClause+`
		) daily
		GROUP BY date
		ORDER BY date DESC
	`, args...).Scan(&results).Error

	if err != nil {
		return nil, err
	}
	return results, nil
}

// TaxSummary aggregates output VAT from invoices net of completed returns,
// input VAT from received purchases, and withholding on received purchases.
func (r *repository) TaxSummary(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*TaxSummary, error) {
	summary := &TaxSummary{From: from, To: to, OutputByRate: []TaxRateSummary{}, InputByRate: []TaxRateSummary{}}
	outputLocation, returnLocation, inputLocation, withholdingLocation := "", "", "", ""
	outputArgs := []any{businessID, from, to}
	if locationID != nil {
		outputLocation = " AND s.location_id = ?"
		returnLocation = " AND sr.location_id = ?"
		inputLocation = " AND p.location_id = ?"
		withholdingLocation = " AND location_id = ?"
		outputArgs = append(outputArgs, *locationID)
	}
	outputArgs = append(outputArgs, businessID, from, to)
	if locationID != nil {
		outputArgs = append(outputArgs, *locationID)
	}
	inputArgs := []any{businessID, from, to}
	withholdingArgs := []any{businessID, from, to}
	if locationID != nil {
		inputArgs = append(inputArgs, *locationID)
		withholdingArgs = append(withholdingArgs, *locationID)
	}

	err := r.db.Raw(`
		WITH entries AS (
			SELECT li.tax_rate_id, li.tax_name, li.tax_rate_bps, li.tax_amount
			FROM sale_line_items li
			JOIN invoices i ON i.sale_id = li.sale_id
			JOIN sales s ON s.id = i.sale_id
			WHERE i.business_id = ? AND i.issue_date BETWEEN ? AND ?`+outputLocation+`
			UNION ALL
			SELECT ri.tax_rate_id, ri.tax_name, ri.tax_rate_bps, -ri.tax_amount
			FROM sale_return_items ri
			JOIN sale_returns sr ON sr.id = ri.return_id
			WHERE sr.business_id = ? AND sr.status = 'completed' AND sr.created_at BETWEEN ? AND ?`+returnLocation+`
		)
		SELECT tax_rate_id, tax_name, tax_rate_bps, COALESCE(SUM(tax_amount), 0) AS tax_amount
		FROM entries
		GROUP BY tax_rate_id, tax_name, tax_rate_bps
		HAVING SUM(tax_amount) <> 0
		ORDER BY tax_rate_bps DESC`,
		outputArgs...).Scan(&summary.OutputByRate).Error
	if err != nil {
		return nil, err
	}
	err = r.db.Raw(`
		SELECT li.tax_rate_id, li.tax_name, li.tax_rate_bps, COALESCE(SUM(li.tax_amount), 0) AS tax_amount
		FROM purchase_line_items li
		JOIN purchases p ON p.id = li.purchase_id
		WHERE p.business_id = ? AND p.status = 'received' AND p.received_at BETWEEN ? AND ?`+inputLocation+`
		GROUP BY li.tax_rate_id, li.tax_name, li.tax_rate_bps
		HAVING SUM(li.tax_amount) <> 0
		ORDER BY li.tax_rate_bps DESC`,
		inputArgs...).Scan(&summary.InputByRate).Error
	if err != nil {
		return nil, err
	}
	for _, entry := range summary.OutputByRate {
		summary.OutputTax += entry.TaxAmount
	}
	for _, entry := range summary.InputByRate {
		summary.InputTax += entry.TaxAmount
	}
	if err := r.db.Table("purchases").
		Select("COALESCE(SUM(withholding_tax_amount), 0)").
		Where("business_id = ? AND status = 'received' AND received_at BETWEEN ? AND ?"+withholdingLocation, withholdingArgs...).
		Scan(&summary.WithholdingTax).Error; err != nil {
		return nil, err
	}
	summary.NetVATPayable = summary.OutputTax - summary.InputTax
	return summary, nil
}
