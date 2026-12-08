package finance

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	ForecastHorizonDays  = 90
	ForecastLookbackDays = 90
)

var ErrInvalidOpeningCash = errors.New("opening cash cannot be negative")

type ForecastReceivable struct {
	ID           uuid.UUID
	Reference    string
	Counterparty string
	DueDate      time.Time
	Amount       int64
	Overdue      bool
}

type ForecastPayable struct {
	ID           uuid.UUID
	Reference    string
	Counterparty string
	DueDate      time.Time
	Amount       int64
	Overdue      bool
}

type ForecastRecurringCost struct {
	Category        string `json:"category"`
	MonthlyAmount   int64  `json:"monthly_amount"`
	HistoricalTotal int64  `json:"historical_total"`
	LookbackDays    int    `json:"lookback_days"`
	ProjectedAmount int64  `json:"projected_amount"`
}

type ForecastSources struct {
	Receivables  []ForecastReceivable
	Payables     []ForecastPayable
	Recurring    []ForecastRecurringCost
	AsOf         time.Time
	LookbackDays int
}

type ForecastPoint struct {
	Date        time.Time `json:"date"`
	Inflow      int64     `json:"inflow"`
	Outflow     int64     `json:"outflow"`
	Net         int64     `json:"net"`
	ClosingCash int64     `json:"closing_cash"`
}

type ForecastSummary struct {
	Days        int   `json:"days"`
	Inflow      int64 `json:"inflow"`
	Outflow     int64 `json:"outflow"`
	Net         int64 `json:"net"`
	ClosingCash int64 `json:"closing_cash"`
}

type CashFlowForecast struct {
	OpeningCash     int64                   `json:"opening_cash"`
	GeneratedAt     time.Time               `json:"generated_at"`
	HorizonDays     int                     `json:"horizon_days"`
	LookbackDays    int                     `json:"lookback_days"`
	Confidence      string                  `json:"confidence"`
	ConfidenceNotes []string                `json:"confidence_notes"`
	Assumptions     []string                `json:"assumptions"`
	Series          []ForecastPoint         `json:"series"`
	Summaries       []ForecastSummary       `json:"summaries"`
	Receivables     []ForecastReceivable    `json:"receivables"`
	Payables        []ForecastPayable       `json:"payables"`
	Recurring       []ForecastRecurringCost `json:"recurring_costs"`
}

func dateOnly(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func roundDiv(numerator, denominator int64) int64 {
	if denominator == 0 {
		return 0
	}
	if numerator >= 0 {
		return (numerator + denominator/2) / denominator
	}
	return (numerator - denominator/2) / denominator
}

func BuildCashFlowForecast(sources ForecastSources, openingCash int64, now time.Time, horizonDays int) (*CashFlowForecast, error) {
	if openingCash < 0 {
		return nil, ErrInvalidOpeningCash
	}
	if horizonDays <= 0 {
		horizonDays = ForecastHorizonDays
	}
	today := dateOnly(now)
	end := today.AddDate(0, 0, horizonDays-1)
	netByDay := make([]int64, horizonDays)
	dayIndex := func(date time.Time) int {
		date = dateOnly(date)
		if date.Before(today) {
			date = today
		}
		if date.After(end) {
			return -1
		}
		return int(date.Sub(today).Hours() / 24)
	}

	receivables := make([]ForecastReceivable, 0, len(sources.Receivables))
	for _, row := range sources.Receivables {
		if row.Amount <= 0 {
			continue
		}
		row.Overdue = dateOnly(row.DueDate).Before(today)
		index := dayIndex(row.DueDate)
		if index >= 0 {
			netByDay[index] += row.Amount
		}
		receivables = append(receivables, row)
	}
	payables := make([]ForecastPayable, 0, len(sources.Payables))
	for _, row := range sources.Payables {
		if row.Amount <= 0 {
			continue
		}
		row.Overdue = dateOnly(row.DueDate).Before(today)
		index := dayIndex(row.DueDate)
		if index >= 0 {
			netByDay[index] -= row.Amount
		}
		payables = append(payables, row)
	}

	lookback := sources.LookbackDays
	if lookback <= 0 {
		lookback = ForecastLookbackDays
	}
	var recurringTotal int64
	recurring := make([]ForecastRecurringCost, 0, len(sources.Recurring))
	for _, row := range sources.Recurring {
		if row.HistoricalTotal <= 0 {
			continue
		}
		projected := roundDiv(row.HistoricalTotal*int64(horizonDays), int64(lookback))
		recurringTotal += projected
		monthly := roundDiv(row.HistoricalTotal*30, int64(lookback))
		recurring = append(recurring, ForecastRecurringCost{
			Category: row.Category, MonthlyAmount: monthly, HistoricalTotal: row.HistoricalTotal,
			LookbackDays: lookback, ProjectedAmount: projected,
		})
	}
	if recurringTotal > 0 {
		base := recurringTotal / int64(horizonDays)
		remainder := recurringTotal % int64(horizonDays)
		for i := 0; i < horizonDays; i++ {
			amount := base
			if int64(i) < remainder {
				amount++
			}
			netByDay[i] -= amount
		}
	}

	series := make([]ForecastPoint, 0, horizonDays)
	closing := openingCash
	for i := 0; i < horizonDays; i++ {
		date := today.AddDate(0, 0, i)
		net := netByDay[i]
		closing += net
		inflow := int64(0)
		outflow := int64(0)
		for _, row := range receivables {
			if dayIndex(row.DueDate) == i {
				inflow += row.Amount
			}
		}
		for _, row := range payables {
			if dayIndex(row.DueDate) == i {
				outflow += row.Amount
			}
		}
		if recurringTotal > 0 {
			base := recurringTotal / int64(horizonDays)
			outflow += base
			if int64(i) < recurringTotal%int64(horizonDays) {
				outflow++
			}
		}
		series = append(series, ForecastPoint{Date: date, Inflow: inflow, Outflow: outflow, Net: net, ClosingCash: closing})
	}

	summaries := make([]ForecastSummary, 0, 3)
	for _, days := range []int{30, 60, 90} {
		if days > horizonDays {
			continue
		}
		var inflow, outflow int64
		for _, point := range series[:days] {
			inflow += point.Inflow
			outflow += point.Outflow
		}
		summaries = append(summaries, ForecastSummary{Days: days, Inflow: inflow, Outflow: outflow, Net: inflow - outflow, ClosingCash: series[days-1].ClosingCash})
	}

	forecast := &CashFlowForecast{
		OpeningCash: openingCash, GeneratedAt: now, HorizonDays: horizonDays, LookbackDays: lookback,
		Series: series, Summaries: summaries, Receivables: receivables, Payables: payables, Recurring: recurring,
	}
	forecast.Assumptions = []string{
		"Open invoice balances are treated as cash on their due date.",
		"Overdue invoices and payables are assumed settled today.",
		"Recurring costs use the average of expenses over the last 90 days and are spread evenly across the horizon.",
		"New sales not yet invoiced, taxes, and unscheduled costs are excluded.",
		"Expenses are business-wide and are not split by location.",
	}
	forecast.Confidence = "low"
	forecast.ConfidenceNotes = []string{"No open receivables, payables, or historical expenses were found."}
	if len(receivables) > 0 || len(payables) > 0 || recurringTotal > 0 {
		forecast.Confidence = "medium"
		forecast.ConfidenceNotes = []string{"Projection uses recorded due dates and historical expense averages."}
	}
	if len(receivables) > 0 && len(payables) > 0 && recurringTotal > 0 {
		forecast.Confidence = "high"
		forecast.ConfidenceNotes = []string{"Receivables, payables, and recurring cost history are all present."}
	}
	if len(receivables) == 0 {
		forecast.ConfidenceNotes = append(forecast.ConfidenceNotes, "No open receivables were found.")
	}
	if len(payables) == 0 {
		forecast.ConfidenceNotes = append(forecast.ConfidenceNotes, "No due-dated payables were found.")
	}
	if recurringTotal == 0 {
		forecast.ConfidenceNotes = append(forecast.ConfidenceNotes, "No historical expenses were found for recurring cost estimates.")
	}
	return forecast, nil
}
