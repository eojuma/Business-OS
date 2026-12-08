package finance

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Summary struct {
	Revenue          int64 `json:"revenue"`
	CostOfGoods      int64 `json:"cost_of_goods"`
	GrossProfit      int64 `json:"gross_profit"`
	Expenses         int64 `json:"expenses"`
	NetProfit        int64 `json:"net_profit"`
	PurchasePayments int64 `json:"purchase_payments"`
	CashFlow         int64 `json:"cash_flow"`
}

type Repository interface {
	CreateExpense(*Expense) error
	ListExpenses(businessID uuid.UUID, from, to time.Time) ([]Expense, error)
	DeleteExpense(id, businessID uuid.UUID) error
	Summary(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*Summary, error)
	ForecastSources(businessID uuid.UUID, locationID *uuid.UUID, today time.Time, horizonDays int) (*ForecastSources, error)
}

type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository           { return &repository{db: db} }
func (r *repository) CreateExpense(e *Expense) error { return r.db.Create(e).Error }
func (r *repository) ListExpenses(businessID uuid.UUID, from, to time.Time) ([]Expense, error) {
	var items []Expense
	err := r.db.Where("business_id = ? AND incurred_at BETWEEN ? AND ?", businessID, from, to).Order("incurred_at desc").Find(&items).Error
	return items, err
}
func (r *repository) DeleteExpense(id, businessID uuid.UUID) error {
	result := r.db.Where("id = ? AND business_id = ?", id, businessID).Delete(&Expense{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrExpenseNotFound
	}
	return nil
}
func (r *repository) Summary(businessID uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*Summary, error) {
	var summary Summary
	locationClause := ""
	args := []any{businessID, from, to}
	if locationID != nil {
		locationClause = " AND location_id = ?"
		args = append(args, *locationID)
	}
	var grossRevenue int64
	if err := r.db.Table("sales").Select("COALESCE(SUM(total_amount), 0)").Where("business_id = ? AND created_at BETWEEN ? AND ?"+locationClause, args...).Scan(&grossRevenue).Error; err != nil {
		return nil, err
	}
	var costOfGoods int64
	costArgs := []any{businessID, from, to}
	costLocation := ""
	if locationID != nil {
		costLocation = " AND s.location_id = ?"
		costArgs = append(costArgs, *locationID)
	}
	if err := r.db.Table("sale_line_items li").Select("COALESCE(SUM(li.quantity * li.unit_cost), 0)").Joins("JOIN sales s ON s.id = li.sale_id").Where("s.business_id = ? AND s.created_at BETWEEN ? AND ?"+costLocation, costArgs...).Scan(&costOfGoods).Error; err != nil {
		return nil, err
	}
	if err := r.db.Table("expenses").Select("COALESCE(SUM(amount), 0)").Where("business_id = ? AND incurred_at BETWEEN ? AND ?", businessID, from, to).Scan(&summary.Expenses).Error; err != nil {
		return nil, err
	}
	purchaseArgs := []any{businessID, from, to}
	if locationID != nil {
		purchaseArgs = append(purchaseArgs, *locationID)
	}
	if err := r.db.Table("purchases").Select("COALESCE(SUM(amount_paid), 0)").Where("business_id = ? AND status = 'received' AND received_at BETWEEN ? AND ?"+locationClause, purchaseArgs...).Scan(&summary.PurchasePayments).Error; err != nil {
		return nil, err
	}

	// Completed customer returns reduce revenue and cost of goods. Only cash
	// refunds leave the business; credit notes settle against receivables.
	var refundedRevenue, returnedCost, cashRefunds int64
	if err := r.db.Raw(`
		SELECT COALESCE(SUM(refund_amount), 0)
		FROM sale_returns
		WHERE business_id = ? AND status = 'completed' AND created_at BETWEEN ? AND ?`+locationClause+`
	`, args...).Scan(&refundedRevenue).Error; err != nil {
		return nil, err
	}
	if err := r.db.Raw(`
		SELECT COALESCE(SUM(refund_amount), 0)
		FROM sale_returns
		WHERE business_id = ? AND status = 'completed' AND refund_method = 'cash' AND created_at BETWEEN ? AND ?`+locationClause+`
	`, args...).Scan(&cashRefunds).Error; err != nil {
		return nil, err
	}
	if err := r.db.Raw(`
		SELECT COALESCE(SUM(ri.quantity * ri.unit_cost), 0)
		FROM sale_return_items ri
		JOIN sale_returns r ON r.id = ri.return_id
		WHERE r.business_id = ? AND r.status = 'completed' AND r.created_at BETWEEN ? AND ?
	`, businessID, from, to).Scan(&returnedCost).Error; err != nil {
		return nil, err
	}

	summary.Revenue = grossRevenue - refundedRevenue
	summary.CostOfGoods = costOfGoods - returnedCost
	summary.GrossProfit = summary.Revenue - summary.CostOfGoods
	summary.NetProfit = summary.GrossProfit - summary.Expenses
	summary.CashFlow = grossRevenue - summary.Expenses - summary.PurchasePayments - cashRefunds
	return &summary, nil
}
