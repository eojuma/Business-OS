package assistant

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/analytics"
	"github.com/businessos/backend/internal/modules/purchases"
	"github.com/google/uuid"
)

const hammerName = "Hammer"

type fakeAI struct {
	reply string
	err   error
}

func (f *fakeAI) Complete(string) (string, error) { return f.reply, f.err }

type fakeProducts struct{ items []ProductInfo }

func (f *fakeProducts) List(uuid.UUID) ([]ProductInfo, error) { return f.items, nil }

type fakeSales struct{ calls int }

func (f *fakeSales) CreateSale(uuid.UUID, []SaleItem) (*SaleResult, error) {
	f.calls++
	return &SaleResult{ID: uuid.New(), TotalAmount: 123}, nil
}

type fakeAnalytics struct {
	overview    OverviewInfo
	topProducts []TopProductInfo
}

func (f *fakeAnalytics) Overview(uuid.UUID, time.Time, time.Time) (*OverviewInfo, error) {
	return &f.overview, nil
}
func (f *fakeAnalytics) TopProducts(uuid.UUID, time.Time, time.Time, int) ([]TopProductInfo, error) {
	if f.topProducts != nil {
		return f.topProducts, nil
	}
	return []TopProductInfo{{ProductName: "Cement", QuantitySold: 5, Profit: 1000}}, nil
}
func (f *fakeAnalytics) SlowMoving(uuid.UUID, int) ([]SlowMovingInfo, error) {
	return nil, nil
}

type fakeInventory struct {
	byProduct map[uuid.UUID]int64
	total     int64
	low       []StockLevelInfo
}

func (f *fakeInventory) Quantity(_ uuid.UUID, productID uuid.UUID) (int64, error) {
	return f.byProduct[productID], nil
}
func (f *fakeInventory) TotalQuantity(uuid.UUID) (int64, error) { return f.total, nil }
func (f *fakeInventory) LowStock(uuid.UUID) ([]StockLevelInfo, error) {
	return f.low, nil
}

type fakeReceivables struct{ debtors []DebtorInfo }

func (f *fakeReceivables) Debtors(uuid.UUID) ([]DebtorInfo, error) { return f.debtors, nil }

type fakePayables struct{ owed []SupplierDebtInfo }

func (f *fakePayables) SuppliersOwed(uuid.UUID) ([]SupplierDebtInfo, error) { return f.owed, nil }

type fakeSalesTrend struct {
	series []analytics.SeriesPoint
	comp   *analytics.Comparison
}

func (f *fakeSalesTrend) SalesSeries(uuid.UUID, time.Time, time.Time, string) ([]analytics.SeriesPoint, error) {
	if f.series != nil {
		return f.series, nil
	}
	return []analytics.SeriesPoint{
		{Period: "2024-01-01", Revenue: 10000, Units: 5, Profit: 3000},
		{Period: "2024-01-02", Revenue: 15000, Units: 8, Profit: 4500},
	}, nil
}
func (f *fakeSalesTrend) ComparePeriods(uuid.UUID, time.Time, time.Time, time.Time, time.Time) (*analytics.Comparison, error) {
	if f.comp != nil {
		return f.comp, nil
	}
	return &analytics.Comparison{
		Period1: analytics.PeriodMetrics{Revenue: 12000, Units: 6, Profit: 3600, Margin: 30, SaleCount: 3},
		Period2: analytics.PeriodMetrics{Revenue: 10000, Units: 5, Profit: 3000, Margin: 30, SaleCount: 2},
		Change:  analytics.PeriodChange{RevenuePct: 20, UnitsPct: 20, ProfitPct: 20, MarginPct: 0},
	}, nil
}

type fakeExpenses struct {
	total     int64
	suppliers []purchases.SupplierSpend
}

func (f *fakeExpenses) PurchaseTotal(uuid.UUID, time.Time, time.Time) (int64, error) {
	if f.total != 0 {
		return f.total, nil
	}
	return 5000, nil
}
func (f *fakeExpenses) PurchaseBySupplier(uuid.UUID, time.Time, time.Time) ([]purchases.SupplierSpend, error) {
	if f.suppliers != nil {
		return f.suppliers, nil
	}
	return []purchases.SupplierSpend{{SupplierName: "Test Supplier", Amount: 5000, OrderCount: 2, OnTimeRate: 1.0, Outstanding: 1000}}, nil
}

type fakeInvoices struct{ open []OpenInvoiceInfo }

func (f *fakeInvoices) OpenInvoices(uuid.UUID) ([]OpenInvoiceInfo, error) { return f.open, nil }

type serviceDeps struct {
	reply       string
	products    []ProductInfo
	sales       *fakeSales
	analytics   *fakeAnalytics
	inventory   *fakeInventory
	receivables *fakeReceivables
	payables    *fakePayables
	salesTrend  *fakeSalesTrend
	expenses    *fakeExpenses
	invoices    *fakeInvoices
}

func newServiceWith(d serviceDeps) Service {
	if d.sales == nil {
		d.sales = &fakeSales{}
	}
	if d.analytics == nil {
		d.analytics = &fakeAnalytics{overview: OverviewInfo{Revenue: 50000, Profit: 12000, SaleCount: 4, UnitsSold: 9, CustomerCredit: 7500, LowStockCount: 2}}
	}
	if d.inventory == nil {
		d.inventory = &fakeInventory{}
	}
	if d.receivables == nil {
		d.receivables = &fakeReceivables{}
	}
	if d.payables == nil {
		d.payables = &fakePayables{}
	}
	if d.salesTrend == nil {
		d.salesTrend = &fakeSalesTrend{}
	}
	if d.expenses == nil {
		d.expenses = &fakeExpenses{}
	}
	if d.invoices == nil {
		d.invoices = &fakeInvoices{}
	}
	return NewService(
		&fakeAI{reply: d.reply},
		&fakeProducts{items: d.products},
		d.sales,
		d.analytics,
		d.inventory,
		d.receivables,
		d.payables,
		d.salesTrend,
		d.expenses,
		d.invoices,
	)
}

func buildService(reply string, products []ProductInfo, sales *fakeSales, inventory *fakeInventory, receivables *fakeReceivables, payables *fakePayables, salesTrend *fakeSalesTrend, expenses *fakeExpenses) Service {
	return newServiceWith(serviceDeps{
		reply:       reply,
		products:    products,
		sales:       sales,
		inventory:   inventory,
		receivables: receivables,
		payables:    payables,
		salesTrend:  salesTrend,
		expenses:    expenses,
	})
}

func newTestService(reply string, products []ProductInfo, sales *fakeSales) Service {
	return buildService(reply, products, sales, nil, nil, nil, nil, nil)
}

func TestInterpretSalePreviewDoesNotWrite(t *testing.T) {
	sales := &fakeSales{}
	svc := newTestService(
		`{"intent":"record_sale","product_name":"cement","quantity":3}`,
		[]ProductInfo{{ID: uuid.New(), Name: "Cement 50kg", Price: 45050}}, //nolint:goconst
		sales,
	)

	preview, err := svc.Interpret(uuid.New(), "sold 3 cement", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if preview.Kind != "sale" || !preview.Understood {
		t.Fatalf("got kind=%q understood=%v, want a sale preview", preview.Kind, preview.Understood)
	}
	if preview.TotalAmount != 135150 {
		t.Fatalf("got total %d, want 135150", preview.TotalAmount)
	}
	if sales.calls != 0 {
		t.Fatalf("Interpret wrote to the database (%d sale calls); writes must wait for Confirm", sales.calls)
	}
}

func TestConfirmPerformsWrite(t *testing.T) {
	sales := &fakeSales{}
	svc := newTestService("", nil, sales)

	if _, err := svc.Confirm(uuid.New(), uuid.New(), 2); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sales.calls != 1 {
		t.Fatalf("got %d sale calls, want 1 after Confirm", sales.calls)
	}
}

func TestAnswerProfitToday(t *testing.T) {
	svc := newTestService(`{"intent":"profit_today"}`, nil, &fakeSales{})

	preview, err := svc.Interpret(uuid.New(), "what is the profit today", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if preview.Kind != "answer" {
		t.Fatalf("got kind %q, want answer", preview.Kind)
	}
	if !strings.Contains(preview.Message, "120.00") {
		t.Fatalf("message %q does not contain the computed profit", preview.Message)
	}
}

func TestAnswerCategoryCount(t *testing.T) {
	svc := newTestService(
		`{"intent":"category_count"}`,
		[]ProductInfo{
			{Name: "Cement 50kg", Category: "Building"},
			{Name: hammerName, Category: "Tools"},
			{Name: "Nails", Category: "Building"},
		},
		&fakeSales{},
	)

	preview, err := svc.Interpret(uuid.New(), "how many product categories do i have?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "2") || !strings.Contains(preview.Message, "Building") {
		t.Fatalf("message %q does not reflect 2 distinct categories", preview.Message)
	}
}

func TestUnknownIntentGivesHelp(t *testing.T) {
	svc := newTestService(`{"intent":"unknown"}`, nil, &fakeSales{})

	preview, err := svc.Interpret(uuid.New(), "hello there", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if preview.Message != unknownAnswer {
		t.Fatalf("got %q, want the help message", preview.Message)
	}
}

func TestAnswerProductStockWithPhrase(t *testing.T) {
	cementID := uuid.New()
	svc := buildService(
		`{"intent":"product_stock","product_name":"bags of cement"}`,
		[]ProductInfo{{ID: cementID, Name: "Cement 50kg", Unit: "bag", Price: 45050}},
		nil,
		&fakeInventory{byProduct: map[uuid.UUID]int64{cementID: 17}, total: 30},
		nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "how many bags of cement are left?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "Cement 50kg") || !strings.Contains(preview.Message, "17 bags") {
		t.Fatalf("got %q, want the cement stock level of 17 bags", preview.Message)
	}
}

func TestAnswerTotalStock(t *testing.T) {
	svc := buildService(
		`{"intent":"total_stock"}`,
		[]ProductInfo{{Name: "Cement 50kg"}, {Name: hammerName}},
		nil,
		&fakeInventory{total: 42},
		nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "how many items are left?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "42") || !strings.Contains(preview.Message, "2 product") {
		t.Fatalf("got %q, want 42 units across 2 products", preview.Message)
	}
}

func TestAnswerProductPrice(t *testing.T) {
	svc := buildService(
		`{"intent":"product_price","product_name":"cement"}`,
		[]ProductInfo{{ID: uuid.New(), Name: "Cement 50kg", Unit: "bag", Price: 45050}},
		nil, nil, nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "what is the price a single bag of cement?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "450.50") || !strings.Contains(preview.Message, "bag") {
		t.Fatalf("got %q, want the cement price per bag", preview.Message)
	}
}

func TestFollowUpResolvesSingleProduct(t *testing.T) {
	svc := buildService(
		`{"intent":"product_price"}`,
		[]ProductInfo{{ID: uuid.New(), Name: "Cement 50kg", Unit: "bag", Price: 45050}},
		nil, nil, nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "what is the price of each?", []Message{{Role: "assistant", Text: "Cement 50kg: 17 bags left in stock."}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "Cement 50kg") || !strings.Contains(preview.Message, "450.50") {
		t.Fatalf("got %q, want the single product's price", preview.Message)
	}
}

func TestAnswerProductList(t *testing.T) {
	svc := newTestService(
		`{"intent":"product_list"}`,
		[]ProductInfo{{Name: "Cement 50kg"}, {Name: hammerName}},
		nil,
	)

	preview, err := svc.Interpret(uuid.New(), "what products do i have?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "Cement 50kg") || !strings.Contains(preview.Message, hammerName) {
		t.Fatalf("got %q, want both product names", preview.Message)
	}
}

func TestAnswerLowStockItems(t *testing.T) {
	hammerID := uuid.New()
	svc := buildService(
		`{"intent":"low_stock_items"}`,
		[]ProductInfo{{ID: hammerID, Name: hammerName}},
		nil,
		&fakeInventory{low: []StockLevelInfo{{ProductID: hammerID, Quantity: 1, Threshold: 3}}},
		nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "which items are running low?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, hammerName) || !strings.Contains(preview.Message, "1 left") {
		t.Fatalf("got %q, want Hammer flagged as low", preview.Message)
	}
}

func TestAnswerCustomerDebtList(t *testing.T) {
	svc := buildService(
		`{"intent":"customer_debt_list"}`,
		nil, nil, nil,
		&fakeReceivables{debtors: []DebtorInfo{{Name: "Jane", Balance: 25000}}},
		nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "who owes me money?", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "Jane") || !strings.Contains(preview.Message, "250.00") {
		t.Fatalf("got %q, want Jane owing 250.00", preview.Message)
	}
}

func TestAIErrorReturnsFriendlyAnswer(t *testing.T) {
	svc := NewService(
		&fakeAI{err: errors.New("boom")},
		&fakeProducts{}, &fakeSales{},
		&fakeAnalytics{}, &fakeInventory{}, &fakeReceivables{}, &fakePayables{},
		&fakeSalesTrend{}, &fakeExpenses{}, &fakeInvoices{},
	)

	preview, err := svc.Interpret(uuid.New(), "sold 3 cement", nil)
	if err != nil {
		t.Fatalf("expected a friendly answer, got error: %v", err)
	}
	if preview.Kind != "answer" || !strings.Contains(preview.Message, "try again") {
		t.Fatalf("got kind=%q message=%q, want a friendly retry answer", preview.Kind, preview.Message)
	}
}

func TestAnswerSalesTrendReportsGrowth(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"sales_trend","date_from":"2024-01-01","date_to":"2024-01-10"}`,
		salesTrend: &fakeSalesTrend{series: []analytics.SeriesPoint{
			{Period: "2024-01-01", Revenue: 10000, Units: 5, Profit: 3000},
			{Period: "2024-01-10", Revenue: 15000, Units: 8, Profit: 4500},
		}},
	})

	preview, err := svc.Interpret(uuid.New(), "sales trend jan 1 to jan 10", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Sales trend", "Revenue", "Growth", "revenue +50.0%", "units +60.0%"} {
		if !strings.Contains(preview.Message, want) {
			t.Fatalf("message %q missing %q", preview.Message, want)
		}
	}
}

func TestAnswerSalesComparison(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"sales_comparison","date_from":"2024-02-01","date_to":"2024-02-29"}`,
	})

	preview, err := svc.Interpret(uuid.New(), "this month vs last month", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Comparison", "Revenue", "+20.0%"} {
		if !strings.Contains(preview.Message, want) {
			t.Fatalf("message %q missing %q", preview.Message, want)
		}
	}
}

func TestAnswerFinancialHealth(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"financial_health","date_from":"2024-01-01","date_to":"2024-01-31"}`,
	})

	preview, err := svc.Interpret(uuid.New(), "how is my financial health", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Financial health", "Net cash flow: KSh 450.00", "Gross margin: 24.0%"} {
		if !strings.Contains(preview.Message, want) {
			t.Fatalf("message %q missing %q", preview.Message, want)
		}
	}
}

func TestAnswerMargins(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"margins","date_from":"2024-01-01","date_to":"2024-01-31"}`,
		analytics: &fakeAnalytics{topProducts: []TopProductInfo{
			{ProductName: "Cement", Revenue: 10000, Profit: 3000},
		}},
	})

	preview, err := svc.Interpret(uuid.New(), "what are my margins by product", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Margins", "Cement", "30.0%"} {
		if !strings.Contains(preview.Message, want) {
			t.Fatalf("message %q missing %q", preview.Message, want)
		}
	}
}

func TestAnswerSupplierPerformanceByName(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"supplier_performance","product_name":"Test Supplier"}`,
	})

	preview, err := svc.Interpret(uuid.New(), "how is Test Supplier doing", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Supplier: Test Supplier", "On-time delivery", "Outstanding balance"} {
		if !strings.Contains(preview.Message, want) {
			t.Fatalf("message %q missing %q", preview.Message, want)
		}
	}
}

func TestAnswerSupplierPerformanceUnknownName(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"supplier_performance","product_name":"Ghost Co"}`,
	})

	preview, err := svc.Interpret(uuid.New(), "how is Ghost Co doing", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "No supplier matched") || !strings.Contains(preview.Message, "Test Supplier") {
		t.Fatalf("message %q should report no match and list suppliers", preview.Message)
	}
}

func TestAnswerSupplierPerformanceFollowUpFromHistory(t *testing.T) {
	svc := newServiceWith(serviceDeps{reply: `{"intent":"supplier_performance"}`})

	preview, err := svc.Interpret(uuid.New(), "how much did I spend with them?", []Message{
		{Role: "assistant", Text: "Supplier: Test Supplier (KSh 50.00, 2 orders, 100% on-time)"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "Supplier: Test Supplier") {
		t.Fatalf("message %q should resolve Test Supplier from history", preview.Message)
	}
}

func TestAnswerReceivablesAgingBuckets(t *testing.T) {
	now := time.Now()
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"receivables_aging"}`,
		invoices: &fakeInvoices{open: []OpenInvoiceInfo{
			{Remaining: 2000, DueDate: now.AddDate(0, 0, 5)},
			{Remaining: 3000, DueDate: now.AddDate(0, 0, -95)},
		}},
	})

	preview, err := svc.Interpret(uuid.New(), "what is my receivables aging", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Current (not yet due)", "90+ days overdue", "Outstanding total: KSh 50.00"} {
		if !strings.Contains(preview.Message, want) {
			t.Fatalf("message %q missing %q", preview.Message, want)
		}
	}
}

func TestAnswerForecastNeedsSevenDays(t *testing.T) {
	svc := newServiceWith(serviceDeps{
		reply: `{"intent":"forecast","date_from":"2024-01-01","date_to":"2024-01-03"}`,
		salesTrend: &fakeSalesTrend{series: []analytics.SeriesPoint{
			{Period: "2024-01-01", Revenue: 1000, Units: 1, Profit: 200},
		}},
	})

	preview, err := svc.Interpret(uuid.New(), "forecast next week", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "at least 7 days") {
		t.Fatalf("message %q should explain it needs more data", preview.Message)
	}
}

func TestAnswerForecastProducesProjection(t *testing.T) {
	series := make([]analytics.SeriesPoint, 7)
	for i := range series {
		series[i] = analytics.SeriesPoint{Period: "2024-01-0" + string(rune('1'+i)), Revenue: 700, Units: 7, Profit: 200}
	}
	svc := newServiceWith(serviceDeps{
		reply:      `{"intent":"forecast","date_from":"2024-01-01","date_to":"2024-01-07"}`,
		salesTrend: &fakeSalesTrend{series: series},
	})

	preview, err := svc.Interpret(uuid.New(), "forecast next week", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "forecast") || !strings.Contains(preview.Message, "Expected revenue") {
		t.Fatalf("message %q should contain a projection", preview.Message)
	}
}

func TestAmbiguousProductNameAsksForSpecifics(t *testing.T) {
	svc := buildService(
		`{"intent":"product_price","product_name":"cement"}`,
		[]ProductInfo{{Name: "Cement 50kg"}, {Name: "Cement 32.5kg"}},
		nil, nil, nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "price of cement", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "more than one product") {
		t.Fatalf("message %q should ask for a more specific product", preview.Message)
	}
}

func TestProductFollowUpFromHistory(t *testing.T) {
	svc := buildService(
		`{"intent":"product_price"}`,
		[]ProductInfo{
			{ID: uuid.New(), Name: "Cement 50kg", Unit: "bag", Price: 45050},
			{ID: uuid.New(), Name: hammerName, Unit: "piece", Price: 5000},
		},
		nil, nil, nil, nil, nil, nil,
	)

	preview, err := svc.Interpret(uuid.New(), "what is the price of it?", []Message{
		{Role: "assistant", Text: "Cement 50kg: 17 bags left in stock."},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(preview.Message, "Cement 50kg") || !strings.Contains(preview.Message, "450.50") {
		t.Fatalf("message %q should resolve the product from history", preview.Message)
	}
}

func TestMalformedModelReplyFallsBack(t *testing.T) {
	svc := newTestService("not json at all", nil, &fakeSales{})

	preview, err := svc.Interpret(uuid.New(), "anything", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if preview.Message != unknownAnswer {
		t.Fatalf("got %q, want the deterministic fallback", preview.Message)
	}
}

func TestParseDateRange(t *testing.T) {
	from, to, err := parseDateRange("2024-01-01", "2024-03-31")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if from.Format("2006-01-02") != "2024-01-01" || to.Format("2006-01-02") != "2024-03-31" {
		t.Fatalf("got %s..%s, want 2024-01-01..2024-03-31", from, to)
	}

	if _, _, err := parseDateRange("nope", ""); err == nil {
		t.Fatal("expected error for invalid date_from")
	}
	if _, _, err := parseDateRange("2024-05-01", "2024-04-01"); err == nil {
		t.Fatal("expected error when from is after to")
	}

	defFrom, defTo, err := parseDateRange("", "")
	if err != nil {
		t.Fatalf("unexpected error for defaults: %v", err)
	}
	if !defFrom.Before(defTo) {
		t.Fatalf("default range %s..%s should be ordered", defFrom, defTo)
	}
}

func TestGranularityFor(t *testing.T) {
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		to   time.Time
		want string
	}{
		{base.AddDate(0, 0, 7), "day"},
		{base.AddDate(0, 0, 60), "week"},
		{base.AddDate(0, 0, 400), "month"},
	}
	for _, tc := range cases {
		if got := granularityFor(base, tc.to); got != tc.want {
			t.Fatalf("granularityFor(%s)=%q, want %q", tc.to.Sub(base), got, tc.want)
		}
	}
}
