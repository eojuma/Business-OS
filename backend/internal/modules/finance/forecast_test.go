package finance

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBuildCashFlowForecastMath(t *testing.T) {
	now := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	sources := ForecastSources{
		AsOf:         now,
		LookbackDays: 90,
		Receivables:  []ForecastReceivable{{ID: uuid.New(), Reference: "INV-1", DueDate: now.AddDate(0, 0, 2), Amount: 500}},
		Payables:     []ForecastPayable{{ID: uuid.New(), Reference: "PO-1", DueDate: now.AddDate(0, 0, 5), Amount: 300}},
		Recurring:    []ForecastRecurringCost{{Category: "Rent", HistoricalTotal: 900}},
	}
	forecast, err := BuildCashFlowForecast(sources, 1000, now, 90)
	if err != nil {
		t.Fatalf("BuildCashFlowForecast() error = %v", err)
	}
	if len(forecast.Series) != 90 || len(forecast.Summaries) != 3 {
		t.Fatalf("series/summaries = %d/%d", len(forecast.Series), len(forecast.Summaries))
	}
	if forecast.Series[0].ClosingCash != 990 {
		t.Fatalf("day 0 closing = %d, want 990", forecast.Series[0].ClosingCash)
	}
	if forecast.Series[2].Inflow != 500 || forecast.Series[2].ClosingCash != 1470 {
		t.Fatalf("day 2 = %+v", forecast.Series[2])
	}
	if forecast.Series[5].Outflow != 310 || forecast.Series[5].ClosingCash != 1140 {
		t.Fatalf("day 5 = %+v", forecast.Series[5])
	}
	if forecast.Summaries[0] != (ForecastSummary{Days: 30, Inflow: 500, Outflow: 600, Net: -100, ClosingCash: 900}) {
		t.Fatalf("30-day summary = %+v", forecast.Summaries[0])
	}
	if forecast.Summaries[2].ClosingCash != 300 {
		t.Fatalf("90-day closing = %d, want 300", forecast.Summaries[2].ClosingCash)
	}
	if forecast.Confidence != "high" {
		t.Fatalf("confidence = %q, want high", forecast.Confidence)
	}
}

func TestBuildCashFlowForecastEmptyData(t *testing.T) {
	now := time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)
	forecast, err := BuildCashFlowForecast(ForecastSources{}, 2500, now, 90)
	if err != nil {
		t.Fatalf("BuildCashFlowForecast() error = %v", err)
	}
	for _, point := range forecast.Series {
		if point.Inflow != 0 || point.Outflow != 0 || point.Net != 0 || point.ClosingCash != 2500 {
			t.Fatalf("empty point = %+v", point)
		}
	}
	if forecast.Summaries[0] != (ForecastSummary{Days: 30, ClosingCash: 2500}) {
		t.Fatalf("empty summary = %+v", forecast.Summaries[0])
	}
	if forecast.Confidence != "low" {
		t.Fatalf("confidence = %q, want low", forecast.Confidence)
	}
}

func TestBuildCashFlowForecastClampsOverdueToToday(t *testing.T) {
	now := time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)
	forecast, err := BuildCashFlowForecast(ForecastSources{
		Receivables: []ForecastReceivable{{DueDate: now.AddDate(0, 0, -5), Amount: 100}},
		Payables:    []ForecastPayable{{DueDate: now.AddDate(0, 0, -2), Amount: 40}},
	}, 0, now, 90)
	if err != nil {
		t.Fatalf("BuildCashFlowForecast() error = %v", err)
	}
	if forecast.Series[0].Inflow != 100 || forecast.Series[0].Outflow != 40 || forecast.Series[0].ClosingCash != 60 {
		t.Fatalf("day 0 = %+v", forecast.Series[0])
	}
	if !forecast.Receivables[0].Overdue || !forecast.Payables[0].Overdue {
		t.Fatal("overdue flags were not set")
	}
}

func TestBuildCashFlowForecastRejectsNegativeOpeningCash(t *testing.T) {
	if _, err := BuildCashFlowForecast(ForecastSources{}, -1, time.Now(), 90); err != ErrInvalidOpeningCash {
		t.Fatalf("error = %v, want %v", err, ErrInvalidOpeningCash)
	}
}
