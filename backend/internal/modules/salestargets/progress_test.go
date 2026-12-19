package salestargets

import (
	"testing"

	"github.com/google/uuid"
)

func TestParseMonth(t *testing.T) {
	month, err := ParseMonth("2026-12")
	if err != nil {
		t.Fatalf("ParseMonth: %v", err)
	}
	if got := month.Format("2006-01-02"); got != "2026-12-01" {
		t.Fatalf("month = %q, want 2026-12-01", got)
	}
	for _, raw := range []string{"2026-13", "2026-12-01", "December 2026"} {
		if _, err := ParseMonth(raw); err == nil {
			t.Fatalf("ParseMonth(%q) expected an error", raw)
		}
	}
}

func TestCalculateProgress(t *testing.T) {
	tests := []struct {
		name          string
		target        int64
		actual        int64
		threshold     int
		wantPercent   float64
		wantRemaining int64
		wantThreshold bool
		wantAchieved  bool
		wantStatus    string
	}{
		{"below threshold", 10000, 7999, 80, 79.99, 2001, false, false, StatusInProgress},
		{"exactly threshold", 10000, 8000, 80, 80, 2000, true, false, StatusThresholdReached},
		{"achieved", 10000, 10000, 80, 100, 0, true, true, StatusAchieved},
		{"over achieved", 10000, 12550, 80, 125.5, 0, true, true, StatusAchieved},
		{"rounds percent to two decimals", 3000, 1000, 80, 33.33, 2000, false, false, StatusInProgress},
		{"negative actual", 10000, -250, 80, -2.5, 10250, false, false, StatusInProgress},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateProgress(tt.target, tt.actual, tt.threshold)
			if got.ProgressPercent != tt.wantPercent || got.RemainingAmount != tt.wantRemaining ||
				got.ThresholdReached != tt.wantThreshold || got.Achieved != tt.wantAchieved ||
				got.Status != tt.wantStatus {
				t.Fatalf("CalculateProgress = %+v", got)
			}
		})
	}
}

func TestValidateScope(t *testing.T) {
	id := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	if err := validateScope(ScopeBusiness, nil, ""); err != nil {
		t.Fatalf("business: %v", err)
	}
	if err := validateScope(ScopeProduct, &id, ""); err != nil {
		t.Fatalf("product: %v", err)
	}
	if err := validateScope(ScopeCategory, nil, "Drinks"); err != nil {
		t.Fatalf("category: %v", err)
	}
	if err := validateScope(ScopeProduct, nil, ""); err == nil {
		t.Fatal("product without id should fail")
	}
	if err := validateScope(ScopeCategory, nil, " "); err == nil {
		t.Fatal("blank category should fail")
	}
	if err := validateScope(ScopeBusiness, nil, "Drinks"); err == nil {
		t.Fatal("business with category should fail")
	}
	if err := validateScope("branch", nil, ""); err == nil {
		t.Fatal("unknown scope should fail")
	}
}
