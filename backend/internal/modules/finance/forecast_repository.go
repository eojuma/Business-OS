package finance

import (
	"time"

	"github.com/google/uuid"
)

func (r *repository) ForecastSources(businessID uuid.UUID, locationID *uuid.UUID, today time.Time, horizonDays int) (*ForecastSources, error) {
	horizonEnd := dateOnly(today).AddDate(0, 0, horizonDays)
	receivableArgs := []any{businessID, horizonEnd}
	receivableLocation := ""
	if locationID != nil {
		receivableLocation = " AND s.location_id = ?"
		receivableArgs = append(receivableArgs, *locationID)
	}
	type receivableRow struct {
		ID           uuid.UUID
		Reference    string
		Counterparty string
		DueDate      time.Time
		Amount       int64
	}
	var receivableRows []receivableRow
	if err := r.db.Raw(`
		SELECT i.id, i.invoice_number AS reference,
		       COALESCE(c.name, 'Walk-in customer') AS counterparty,
		       i.due_date, (i.total_amount - i.amount_paid) AS amount
		FROM invoices i
		JOIN sales s ON s.id = i.sale_id
		LEFT JOIN customers c ON c.id = i.customer_id
		WHERE i.business_id = ? AND i.total_amount > i.amount_paid AND i.due_date <= ?`+receivableLocation+`
		ORDER BY i.due_date ASC`, receivableArgs...).Scan(&receivableRows).Error; err != nil {
		return nil, err
	}

	payableArgs := []any{businessID, horizonEnd}
	payableLocation := ""
	if locationID != nil {
		payableLocation = " AND p.location_id = ?"
		payableArgs = append(payableArgs, *locationID)
	}
	type payableRow struct {
		ID           uuid.UUID
		Reference    string
		Counterparty string
		DueDate      time.Time
		Amount       int64
	}
	var payableRows []payableRow
	if err := r.db.Raw(`
		SELECT p.id, p.po_number AS reference, s.name AS counterparty,
		       COALESCE(p.due_date, p.received_at, p.created_at) AS due_date,
		       (p.total_amount - p.amount_paid) AS amount
		FROM purchases p
		JOIN suppliers s ON s.id = p.supplier_id
		WHERE p.business_id = ? AND p.status = 'received'
		  AND p.total_amount > p.amount_paid
		  AND COALESCE(p.due_date, p.received_at, p.created_at) <= ?`+payableLocation+`
		ORDER BY COALESCE(p.due_date, p.received_at, p.created_at) ASC`, payableArgs...).Scan(&payableRows).Error; err != nil {
		return nil, err
	}

	lookbackStart := dateOnly(today).AddDate(0, 0, -ForecastLookbackDays)
	var recurringRows []struct {
		Category string
		Total    int64
	}
	if err := r.db.Table("expenses").
		Select("category, COALESCE(SUM(amount), 0) AS total").
		Where("business_id = ? AND incurred_at >= ? AND incurred_at < ?", businessID, lookbackStart, dateOnly(today).AddDate(0, 0, 1)).
		Group("category").
		Scan(&recurringRows).Error; err != nil {
		return nil, err
	}

	sources := &ForecastSources{AsOf: today, LookbackDays: ForecastLookbackDays}
	for _, row := range receivableRows {
		sources.Receivables = append(sources.Receivables, ForecastReceivable{ID: row.ID, Reference: row.Reference, Counterparty: row.Counterparty, DueDate: row.DueDate, Amount: row.Amount})
	}
	for _, row := range payableRows {
		sources.Payables = append(sources.Payables, ForecastPayable{ID: row.ID, Reference: row.Reference, Counterparty: row.Counterparty, DueDate: row.DueDate, Amount: row.Amount})
	}
	for _, row := range recurringRows {
		sources.Recurring = append(sources.Recurring, ForecastRecurringCost{Category: row.Category, HistoricalTotal: row.Total, LookbackDays: ForecastLookbackDays})
	}
	return sources, nil
}
