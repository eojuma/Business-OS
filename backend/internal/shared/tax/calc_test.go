package tax

import "testing"

func TestLineExclusive(t *testing.T) {
	tests := []struct {
		name             string
		unit, qty, rate  int64
		wantNet, wantTax int64
		wantGross        int64
	}{
		{"zero rate", 1250, 3, 0, 3750, 0, 3750},
		{"sixteen percent", 1000, 1, 1600, 1000, 160, 1160},
		{"half cent rounds up", 625, 1, 1600, 625, 100, 725},
		{"rounds line total once", 333, 3, 1600, 999, 160, 1159},
		{"decimal rate", 10000, 1, 1650, 10000, 1650, 11650},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			net, amount, gross, err := Line(tt.unit, tt.qty, tt.rate, false)
			if err != nil {
				t.Fatalf("Line() error = %v", err)
			}
			if net != tt.wantNet || amount != tt.wantTax || gross != tt.wantGross {
				t.Fatalf("Line() = (%d, %d, %d), want (%d, %d, %d)", net, amount, gross, tt.wantNet, tt.wantTax, tt.wantGross)
			}
		})
	}
}

func TestLineInclusive(t *testing.T) {
	tests := []struct {
		name             string
		unit, qty, rate  int64
		wantNet, wantTax int64
		wantGross        int64
	}{
		{"zero rate", 1250, 2, 0, 2500, 0, 2500},
		{"sixteen percent", 1160, 1, 1600, 1000, 160, 1160},
		{"rounds tax once", 1000, 1, 1600, 862, 138, 1000},
		{"line total", 583, 2, 1600, 1005, 161, 1166},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			net, amount, gross, err := Line(tt.unit, tt.qty, tt.rate, true)
			if err != nil {
				t.Fatalf("Line() error = %v", err)
			}
			if net != tt.wantNet || amount != tt.wantTax || gross != tt.wantGross {
				t.Fatalf("Line() = (%d, %d, %d), want (%d, %d, %d)", net, amount, gross, tt.wantNet, tt.wantTax, tt.wantGross)
			}
		})
	}
}

func TestLineRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name            string
		unit, qty, rate int64
	}{
		{"negative amount", -1, 1, 1600},
		{"zero quantity", 100, 0, 1600},
		{"negative rate", 100, 1, -1},
		{"rate too high", 100, 1, 10001},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, _, err := Line(tt.unit, tt.qty, tt.rate, false); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestProrate(t *testing.T) {
	tests := []struct {
		total, part, whole int64
		want               int64
	}{
		{100, 1, 3, 33},
		{100, 2, 3, 67},
		{101, 1, 2, 51},
		{0, 1, 2, 0},
		{123, 3, 3, 123},
	}
	for _, tt := range tests {
		got, err := Prorate(tt.total, tt.part, tt.whole)
		if err != nil {
			t.Fatalf("Prorate(%d, %d, %d) error = %v", tt.total, tt.part, tt.whole, err)
		}
		if got != tt.want {
			t.Fatalf("Prorate(%d, %d, %d) = %d, want %d", tt.total, tt.part, tt.whole, got, tt.want)
		}
	}
}

func TestProrateRejectsInvalidParts(t *testing.T) {
	if _, err := Prorate(100, 2, 1); err == nil {
		t.Fatal("expected an error when part exceeds whole")
	}
	if _, err := Prorate(100, 0, 0); err == nil {
		t.Fatal("expected an error when whole is zero")
	}
}
