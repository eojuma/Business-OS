package assistant

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/businessos/backend/internal/modules/analytics"
	"github.com/businessos/backend/internal/modules/purchases"
	"github.com/google/uuid"
)

type ProductInfo struct {
	ID       uuid.UUID
	Name     string
	Price    int64
	Unit     string
	Category string
}

type ProductLister interface {
	List(businessID uuid.UUID) ([]ProductInfo, error)
}

type SaleItem struct {
	ProductID uuid.UUID
	Quantity  int64
}

type SaleResult struct {
	ID          uuid.UUID
	TotalAmount int64
}

type SaleCreator interface {
	CreateSale(businessID uuid.UUID, items []SaleItem) (*SaleResult, error)
}

// AnalyticsReader exposes only read-only aggregates. Nothing reachable from
// here writes, so the assistant can answer questions without any confirmation.
type OverviewInfo struct {
	Revenue        int64
	Profit         int64
	SaleCount      int64
	UnitsSold      int64
	CustomerCredit int64
	LowStockCount  int64
}

type TopProductInfo struct {
	ProductName  string
	QuantitySold int64
	Revenue      int64
	Profit       int64
}

type SlowMovingInfo struct {
	ProductName    string
	QuantityOnHand int64
	DaysSinceSale  *int64
}

type AnalyticsReader interface {
	Overview(businessID uuid.UUID, from, to time.Time) (*OverviewInfo, error)
	TopProducts(businessID uuid.UUID, from, to time.Time, limit int) ([]TopProductInfo, error)
	SlowMoving(businessID uuid.UUID, days int) ([]SlowMovingInfo, error)
}

type StockLevelInfo struct {
	ProductID uuid.UUID
	Quantity  int64
	Threshold int64
}

type DebtorInfo struct {
	Name    string
	Balance int64
}

type SupplierDebtInfo struct {
	Name    string
	Balance int64
}

// InventoryReader is read-only: it can look up stock but cannot move it.
type InventoryReader interface {
	Quantity(businessID, productID uuid.UUID) (int64, error)
	TotalQuantity(businessID uuid.UUID) (int64, error)
	LowStock(businessID uuid.UUID) ([]StockLevelInfo, error)
}

type ReceivablesReader interface {
	Debtors(businessID uuid.UUID) ([]DebtorInfo, error)
}

type PayablesReader interface {
	SuppliersOwed(businessID uuid.UUID) ([]SupplierDebtInfo, error)
}

type SalesTrendReader interface {
	SalesSeries(businessID uuid.UUID, from, to time.Time, granularity string) ([]analytics.SeriesPoint, error)
	ComparePeriods(businessID uuid.UUID, from1, to1, from2, to2 time.Time) (*analytics.Comparison, error)
}

type ExpenseReader interface {
	PurchaseTotal(businessID uuid.UUID, from, to time.Time) (int64, error)
	PurchaseBySupplier(businessID uuid.UUID, from, to time.Time) ([]purchases.SupplierSpend, error)
}

// OpenInvoiceInfo is one unsettled invoice, used to build receivables aging.
type OpenInvoiceInfo struct {
	Remaining int64
	DueDate   time.Time
}

// InvoiceReader is read-only: it lists open invoices but never records payments.
type InvoiceReader interface {
	OpenInvoices(businessID uuid.UUID) ([]OpenInvoiceInfo, error)
}

type AgingSummary struct {
	TotalOutstanding int64
	Current          int64
	CurrentCount     int64
	Days1_30         int64
	Days1_30Count    int64
	Days31_60        int64
	Days31_60Count   int64
	Days61_90        int64
	Days61_90Count   int64
	Days90Plus       int64
	Days90PlusCount  int64
	InvoiceCount     int64
}

// Message is one prior turn, sent by the frontend so the assistant can resolve
// follow-ups like "what is the price of each?".
type Message struct {
	Role string
	Text string
}

// Preview is the single response shape for /interpret.
//
// Kind is "sale" when the owner is recording a sale (then the frontend shows
// Confirm/Cancel and nothing is written until Confirm) or "answer" when the
// message was a question (read-only, no buttons).
type Preview struct {
	Kind        string
	Understood  bool
	ProductID   uuid.UUID
	ProductName string
	Quantity    int64
	UnitPrice   int64
	TotalAmount int64
	Message     string
}

type Service interface {
	Interpret(businessID uuid.UUID, text string, history []Message) (*Preview, error)
	Confirm(businessID, productID uuid.UUID, quantity int64) (*SaleResult, error)
}

type service struct {
	ai          AIClient
	products    ProductLister
	sales       SaleCreator
	analytics   AnalyticsReader
	inventory   InventoryReader
	receivables ReceivablesReader
	payables    PayablesReader
	salesTrend  SalesTrendReader
	expenses    ExpenseReader
	invoices    InvoiceReader
}

func NewService(
	ai AIClient,
	products ProductLister,
	sales SaleCreator,
	analytics AnalyticsReader,
	inventory InventoryReader,
	receivables ReceivablesReader,
	payables PayablesReader,
	salesTrend SalesTrendReader,
	expenses ExpenseReader,
	invoices InvoiceReader,
) Service {
	return &service{
		ai:          ai,
		products:    products,
		sales:       sales,
		analytics:   analytics,
		inventory:   inventory,
		receivables: receivables,
		payables:    payables,
		salesTrend:  salesTrend,
		expenses:    expenses,
		invoices:    invoices,
	}
}

const (
	intentRecordSale          = "record_sale"
	intentProductStock        = "product_stock"
	intentTotalStock          = "total_stock"
	intentProductPrice        = "product_price"
	intentProductList         = "product_list"
	intentCategoryList        = "category_list"
	intentLowStockItems       = "low_stock_items"
	intentCustomerDebtList    = "customer_debt_list"
	intentSupplierDebtList    = "supplier_debt_list"
	intentProfitToday         = "profit_today"
	intentProfitWeek          = "profit_this_week"
	intentProfitMonth         = "profit_this_month"
	intentRevenueToday        = "revenue_today"
	intentRevenueWeek         = "revenue_this_week"
	intentRevenueMonth        = "revenue_this_month"
	intentSalesToday          = "sales_today"
	intentProductCount        = "product_count"
	intentCategoryCount       = "category_count"
	intentLowStock            = "low_stock"
	intentCustomerCredit      = "customer_credit"
	intentTopProducts         = "top_products"
	intentSlowMoving          = "slow_moving"
	intentSalesTrend          = "sales_trend"
	intentSalesComparison     = "sales_comparison"
	intentFinancialHealth     = "financial_health"
	intentMargins             = "margins"
	intentSupplierPerformance = "supplier_performance"
	intentSupplierSpend       = "supplier_spend"
	intentReceivablesAging    = "receivables_aging"
	intentForecast            = "forecast"
)

const unknownAnswer = "I can record a sale (try \"sold 3 cement\") or answer questions about stock levels, prices, product and category lists, low stock, who owes you, what you owe suppliers, today's/week's/month's profit and revenue, top sellers and slow-moving items. I can also analyze sales trends over custom date ranges, compare periods, show financial health (revenue, expenses, margins, cash flow), supplier performance (spend, on-time delivery), receivables aging, and give simple forecasts."

type parsedMessage struct {
	Intent      string  `json:"intent"`
	ProductName string  `json:"product_name"`
	Quantity    flexInt `json:"quantity"`
	DateFrom    string  `json:"date_from"`
	DateTo      string  `json:"date_to"`
}

// flexInt accepts a JSON number or a numeric string, since models sometimes
// quote quantities.
type flexInt int64

func (f *flexInt) UnmarshalJSON(data []byte) error {
	raw := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if raw == "" || raw == "null" {
		*f = 0
		return nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return err
	}
	*f = flexInt(int64(value))
	return nil
}

func (s *service) Interpret(businessID uuid.UUID, text string, history []Message) (*Preview, error) {
	raw, err := s.ai.Complete(classifyPrompt(text, history))
	if err != nil {
		log.Printf("assistant: ai request failed: %v", err)
		return answer("I couldn't reach the AI service just now. Please try again in a moment."), nil
	}

	parsed, err := parseMessageJSON(raw)
	if err != nil {
		log.Printf("assistant: could not parse ai response %q: %v", raw, err)
		return answer(unknownAnswer), nil
	}

	intent := strings.ToLower(strings.TrimSpace(parsed.Intent))
	if intent == intentRecordSale {
		return s.previewSale(businessID, parsed)
	}
	return s.answerQuestion(businessID, intent, parsed.ProductName, parsed.DateFrom, parsed.DateTo, history)
}

// previewSale is the only path that can lead to a write, and only after the
// owner clicks Confirm (which calls Confirm -> CreateSale). Interpret itself
// never writes.
func (s *service) previewSale(businessID uuid.UUID, parsed *parsedMessage) (*Preview, error) {
	quantity := int64(parsed.Quantity)
	if parsed.ProductName == "" || quantity <= 0 {
		return answer("I couldn't tell what was sold and how many. Try something like \"sold 10 hammers\"."), nil
	}

	products, err := s.products.List(businessID)
	if err != nil {
		return nil, fmt.Errorf("failed to load products: %w", err)
	}

	matches := matchProducts(products, parsed.ProductName)

	switch len(matches) {
	case 0:
		return answer(fmt.Sprintf("I couldn't find a product matching %q. Check the name and try again.", parsed.ProductName)), nil
	case 1:
		p := matches[0]
		total := p.Price * quantity
		return &Preview{
			Kind:        "sale",
			Understood:  true,
			ProductID:   p.ID,
			ProductName: p.Name,
			Quantity:    quantity,
			UnitPrice:   p.Price,
			TotalAmount: total,
			Message: fmt.Sprintf(
				"Sell %d x %s at %s each — total %s. Confirm?",
				quantity, p.Name, money(p.Price), money(total),
			),
		}, nil
	default:
		return answer(fmt.Sprintf("That matches more than one product: %s. Be more specific.", joinProductNames(matches))), nil
	}
}

// answerQuestion answers from data the code computes. The LLM only chooses the
// intent; it never supplies the numbers and never writes anything.
//
//nolint:gocyclo // single intent-dispatch switch; each case delegates to a focused handler
func (s *service) answerQuestion(businessID uuid.UUID, intent, productName, dateFromStr, dateToStr string, history []Message) (*Preview, error) {
	from, to, err := parseDateRange(dateFromStr, dateToStr)
	if err != nil {
		return answer(fmt.Sprintf("I couldn't understand the date range: %v. Try something like \"Jan 2024 to Mar 2024\" or \"last quarter\".", err)), nil
	}

	switch intent {
	case intentProductStock:
		p, notFound, err := s.resolveProduct(businessID, productName, history)
		if err != nil || notFound != nil {
			return notFound, err
		}
		quantity, err := s.inventory.Quantity(businessID, p.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to load stock level: %w", err)
		}
		return answer(fmt.Sprintf("%s: %d %s left in stock.", p.Name, quantity, pluralize(p.Unit, quantity))), nil

	case intentTotalStock:
		products, err := s.products.List(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load products: %w", err)
		}
		total, err := s.inventory.TotalQuantity(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load total stock: %w", err)
		}
		return answer(fmt.Sprintf("You have %d %s in stock across %d product(s).", total, pluralize("unit", total), len(products))), nil

	case intentProductPrice:
		p, notFound, err := s.resolveProduct(businessID, productName, history)
		if err != nil || notFound != nil {
			return notFound, err
		}
		return answer(fmt.Sprintf("%s costs %s per %s.", p.Name, money(p.Price), unitOr(p.Unit, "unit"))), nil

	case intentProductList:
		products, err := s.products.List(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load products: %w", err)
		}
		if len(products) == 0 {
			return answer("You haven't added any products yet."), nil
		}
		return answer(fmt.Sprintf("You have %d product(s): %s.", len(products), summarizeProductNames(products, 15))), nil

	case intentCategoryList:
		products, err := s.products.List(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load products: %w", err)
		}
		categories := distinctCategories(products)
		if len(categories) == 0 {
			return answer("You haven't set any product categories yet."), nil
		}
		return answer("Your categories: " + strings.Join(categories, ", ") + "."), nil

	case intentLowStockItems:
		levels, err := s.inventory.LowStock(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load low stock: %w", err)
		}
		if len(levels) == 0 {
			return answer("Nothing is low on stock right now."), nil
		}
		products, err := s.products.List(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load products: %w", err)
		}
		names := make(map[uuid.UUID]string, len(products))
		for _, p := range products {
			names[p.ID] = p.Name
		}
		parts := make([]string, len(levels))
		for i, l := range levels {
			name := names[l.ProductID]
			if name == "" {
				name = "Unknown product"
			}
			parts[i] = fmt.Sprintf("%s (%d left)", name, l.Quantity)
		}
		return answer("Running low: " + strings.Join(parts, ", ") + "."), nil

	case intentCustomerDebtList:
		debtors, err := s.receivables.Debtors(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load customers: %w", err)
		}
		if len(debtors) == 0 {
			return answer("No customer owes you anything right now."), nil
		}
		parts := make([]string, len(debtors))
		for i, d := range debtors {
			parts[i] = fmt.Sprintf("%s (%s)", d.Name, money(d.Balance))
		}
		return answer("Customers who owe you: " + strings.Join(parts, ", ") + "."), nil

	case intentSupplierDebtList:
		suppliers, err := s.payables.SuppliersOwed(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load suppliers: %w", err)
		}
		if len(suppliers) == 0 {
			return answer("You don't owe any supplier right now."), nil
		}
		parts := make([]string, len(suppliers))
		for i, sup := range suppliers {
			parts[i] = fmt.Sprintf("%s (%s)", sup.Name, money(sup.Balance))
		}
		return answer("Suppliers you owe: " + strings.Join(parts, ", ") + "."), nil

	case intentProfitToday, intentProfitWeek, intentProfitMonth:
		period := periodOf(intent)
		o, err := s.overview(businessID, period)
		if err != nil {
			return nil, err
		}
		return answer(fmt.Sprintf("Profit %s is %s, from revenue of %s across %d sale(s).", period, money(o.Profit), money(o.Revenue), o.SaleCount)), nil

	case intentRevenueToday, intentRevenueWeek, intentRevenueMonth:
		period := periodOf(intent)
		o, err := s.overview(businessID, period)
		if err != nil {
			return nil, err
		}
		return answer(fmt.Sprintf("Revenue %s is %s across %d sale(s).", period, money(o.Revenue), o.SaleCount)), nil

	case intentSalesToday:
		o, err := s.overview(businessID, "today")
		if err != nil {
			return nil, err
		}
		return answer(fmt.Sprintf("You've made %d sale(s) today, selling %d unit(s).", o.SaleCount, o.UnitsSold)), nil

	case intentProductCount:
		products, err := s.products.List(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load products: %w", err)
		}
		return answer(fmt.Sprintf("You have %d product(s) in your catalogue.", len(products))), nil

	case intentCategoryCount:
		products, err := s.products.List(businessID)
		if err != nil {
			return nil, fmt.Errorf("failed to load products: %w", err)
		}
		categories := distinctCategories(products)
		if len(categories) == 0 {
			return answer("You haven't set any product categories yet."), nil
		}
		return answer(fmt.Sprintf("You have %d categor(ies): %s.", len(categories), strings.Join(categories, ", "))), nil

	case intentLowStock:
		o, err := s.overview(businessID, "today")
		if err != nil {
			return nil, err
		}
		return answer(fmt.Sprintf("You have %d product(s) at or below their low-stock threshold.", o.LowStockCount)), nil

	case intentCustomerCredit:
		o, err := s.overview(businessID, "today")
		if err != nil {
			return nil, err
		}
		return answer(fmt.Sprintf("Customers currently owe you %s in total.", money(o.CustomerCredit))), nil

	case intentTopProducts:
		now := time.Now()
		items, err := s.analytics.TopProducts(businessID, now.AddDate(0, 0, -30), now, 5)
		if err != nil {
			return nil, fmt.Errorf("failed to load top products: %w", err)
		}
		if len(items) == 0 {
			return answer("No sales in the last 30 days, so there's no top seller yet."), nil
		}
		parts := make([]string, len(items))
		for i, p := range items {
			parts[i] = fmt.Sprintf("%s (%d sold, %s profit)", p.ProductName, p.QuantitySold, money(p.Profit))
		}
		return answer("Top sellers over the last 30 days: " + strings.Join(parts, "; ") + "."), nil

	case intentSlowMoving:
		items, err := s.analytics.SlowMoving(businessID, 60)
		if err != nil {
			return nil, fmt.Errorf("failed to load slow-moving products: %w", err)
		}
		if len(items) == 0 {
			return answer("Nothing looks slow-moving over the last 60 days."), nil
		}
		parts := make([]string, len(items))
		for i, p := range items {
			if p.DaysSinceSale == nil {
				parts[i] = fmt.Sprintf("%s (never sold, %d on hand)", p.ProductName, p.QuantityOnHand)
			} else {
				parts[i] = fmt.Sprintf("%s (%d days since last sale, %d on hand)", p.ProductName, *p.DaysSinceSale, p.QuantityOnHand)
			}
		}
		return answer("Slow-moving over the last 60 days: " + strings.Join(parts, "; ") + "."), nil

	case intentSalesTrend:
		return s.answerSalesTrend(businessID, from, to)

	case intentSalesComparison:
		return s.answerSalesComparison(businessID, from, to)

	case intentFinancialHealth:
		return s.answerFinancialHealth(businessID, from, to)

	case intentMargins:
		return s.answerMargins(businessID, from, to)

	case intentSupplierPerformance:
		return s.answerSupplierPerformance(businessID, from, to, productName, history)

	case intentSupplierSpend:
		return s.answerSupplierSpend(businessID, from, to, productName, history)

	case intentReceivablesAging:
		return s.answerReceivablesAging(businessID)

	case intentForecast:
		return s.answerForecast(businessID, from, to)

	default:
		return answer(unknownAnswer), nil
	}
}

func (s *service) overview(businessID uuid.UUID, period string) (*OverviewInfo, error) {
	from, to := rangeFor(period)
	o, err := s.analytics.Overview(businessID, from, to)
	if err != nil {
		return nil, fmt.Errorf("failed to load overview: %w", err)
	}
	return o, nil
}

func (s *service) Confirm(businessID, productID uuid.UUID, quantity int64) (*SaleResult, error) {
	if quantity <= 0 {
		return nil, fmt.Errorf("quantity must be positive")
	}
	return s.sales.CreateSale(businessID, []SaleItem{
		{ProductID: productID, Quantity: quantity},
	})
}

func answer(message string) *Preview {
	return &Preview{Kind: "answer", Understood: true, Message: message}
}

// resolveProduct finds the single product matching a name. When it cannot, it
// returns a ready-to-send answer explaining why instead of an error.
func (s *service) resolveProduct(businessID uuid.UUID, name string, history []Message) (*ProductInfo, *Preview, error) {
	products, err := s.products.List(businessID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load products: %w", err)
	}

	if strings.TrimSpace(name) == "" {
		// Follow-ups like "what is the price of each?" carry no product name.
		// First try to recover one named earlier in the conversation.
		names := make([]string, len(products))
		for i, p := range products {
			names[i] = p.Name
		}
		if resolved := resolveFromHistory(history, names); resolved != "" {
			name = resolved
		} else if len(products) == 1 {
			// With only one product, "it"/"each" is unambiguous.
			return &products[0], nil, nil
		} else {
			return nil, answer("Which product do you mean? Try naming it, like \"cement\"."), nil
		}
	}

	matches := matchProducts(products, name)
	switch len(matches) {
	case 0:
		return nil, answer(fmt.Sprintf("I couldn't find a product matching %q. Check the name and try again.", name)), nil
	case 1:
		return &matches[0], nil, nil
	default:
		return nil, answer(fmt.Sprintf("That matches more than one product: %s. Be more specific.", joinProductNames(matches))), nil
	}
}

// resolveFromHistory scans recent turns (newest first) for a candidate name and
// returns the first one mentioned. It backs deterministic follow-up handling so
// answers do not depend solely on the model re-extracting the entity.
func resolveFromHistory(history []Message, candidates []string) string {
	for i := len(history) - 1; i >= 0; i-- {
		text := strings.ToLower(history[i].Text)
		for _, candidate := range candidates {
			if candidate == "" {
				continue
			}
			if strings.Contains(text, strings.ToLower(candidate)) {
				return candidate
			}
		}
	}
	return ""
}

func classifyPrompt(text string, history []Message) string {
	var b strings.Builder
	b.WriteString(`You route a message from a hardware store owner to one of these intents:

- record_sale: the owner reports a sale. Also extract product_name and quantity.
- product_stock: asking how much of one specific product is left. Extract product_name.
- total_stock: asking how many items or units are left in total, across everything.
- product_price: asking the price of one specific product. Extract product_name.
- product_list: asking to list or name the products.
- category_list: asking to list the product categories.
- low_stock_items: asking which items are running low.
- customer_debt_list: asking who owes money, or for customer balances.
- supplier_debt_list: asking who the business owes, or supplier balances.
- profit_today, profit_this_week, profit_this_month: profit for that period.
- revenue_today, revenue_this_week, revenue_this_month: revenue for that period.
- sales_today: how many sales were made today.
- product_count: asking how many products exist in total.
- category_count: asking how many product categories exist.
- low_stock: asking how many products are running low / below threshold.
- customer_credit: asking how much customers owe in total.
- top_products, slow_moving: questions about best or slow-selling items.
- sales_trend: asking for revenue/units/profit over a custom date range (e.g., "last quarter", "Jan to Mar", "past 6 months"). Extract date_from and date_to as ISO dates (YYYY-MM-DD) when possible.
- sales_comparison: comparing two periods (e.g., "this month vs last month", "Q1 vs Q2"). Extract date_from/date_to for the primary period.
- financial_health: asking for revenue, expenses, margins, cash flow overview.
- margins: asking for gross margin by product or category.
- supplier_performance: asking how a supplier is doing (spend, on-time delivery, balance).
- supplier_spend: asking how much was spent with a supplier over a period.
- receivables_aging: asking about overdue invoices and collection rates.
- forecast: asking for a simple sales projection based on recent trends.
- unknown: anything else.

For product_name, return only the product noun (for example "cement"), never units or quantities. For supplier_performance and supplier_spend, put the supplier name in product_name instead.
For total_stock, product_count, category_count and low_stock, leave product_name empty.
If the owner's message is a follow-up about a product or supplier named earlier ("it", "them", "that one", "the same one"), put that name in product_name using the conversation below.
For date_from and date_to, use ISO format (YYYY-MM-DD) or empty string if not specified. Infer relative dates: "last month" = first to last day of previous month, "this quarter" = current quarter, "past 6 months" = 6 months ago to today. If the owner refers to a period already discussed ("same period", "that range"), reuse its dates from the conversation.`)

	if len(history) > 0 {
		b.WriteString("\n\nRecent conversation, oldest first (use it to resolve \"each\", \"it\" or \"that one\"):\n")
		for _, m := range history {
			role := "owner"
			if m.Role == "assistant" {
				role = "assistant"
			}
			_, _ = fmt.Fprintf(&b, "%s: %s\n", role, m.Text)
		}
	}

	_, _ = fmt.Fprintf(&b, "\n\nRespond with ONLY a JSON object, no markdown fences, no explanation, in exactly this shape:\n{\"intent\": \"<one of the intents above>\", \"product_name\": \"<product noun, or empty string>\", \"quantity\": <number, or 0>, \"date_from\": \"<YYYY-MM-DD or empty>\", \"date_to\": \"<YYYY-MM-DD or empty>\"}\n\nMessage: %q", text)
	return b.String()
}

func parseMessageJSON(raw string) (*parsedMessage, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	// Models sometimes wrap the object in prose; keep only the outer braces.
	if start := strings.Index(cleaned, "{"); start >= 0 {
		if end := strings.LastIndex(cleaned, "}"); end > start {
			cleaned = cleaned[start : end+1]
		}
	}

	var parsed parsedMessage
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil, err
	}
	return &parsed, nil
}

func rangeFor(period string) (time.Time, time.Time) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	switch period {
	case "this week":
		offset := (int(now.Weekday()) + 6) % 7 // Monday = 0
		return startOfDay.AddDate(0, 0, -offset), now
	case "this month":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()), now
	default:
		return startOfDay, now
	}
}

func periodOf(intent string) string {
	switch intent {
	case intentProfitWeek, intentRevenueWeek:
		return "this week"
	case intentProfitMonth, intentRevenueMonth:
		return "this month"
	default:
		return "today"
	}
}

func matchProducts(products []ProductInfo, query string) []ProductInfo {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}

	var matches []ProductInfo
	for _, p := range products {
		if strings.Contains(strings.ToLower(p.Name), query) {
			matches = append(matches, p)
		}
	}
	if len(matches) > 0 {
		return matches
	}

	// Fall back to matching significant words, so "bags of cement" still finds
	// "Cement 50kg" when the model returns the whole phrase as product_name.
	tokens := significantTokens(query)
	if len(tokens) == 0 {
		return nil
	}

	bestScore := 0
	var best []ProductInfo
	for _, p := range products {
		name := strings.ToLower(p.Name)
		score := 0
		for _, token := range tokens {
			if strings.Contains(name, token) {
				score++
			}
		}
		if score == 0 {
			continue
		}
		switch {
		case score > bestScore:
			bestScore = score
			best = []ProductInfo{p} //nolint:prealloc
		case score == bestScore:
			best = append(best, p)
		}
	}
	return best
}

var matchStopwords = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "is": true, "are": true,
	"how": true, "many": true, "much": true, "left": true, "stock": true,
	"have": true, "do": true, "i": true, "we": true, "in": true, "on": true,
	"at": true, "for": true, "price": true, "cost": true, "each": true,
	"per": true, "single": true, "item": true, "items": true, "unit": true,
	"units": true, "my": true, "what": true, "which": true, "bag": true,
	"bags": true, "box": true, "boxes": true, "piece": true, "pieces": true,
	"pcs": true,
}

func significantTokens(query string) []string {
	fields := strings.FieldsFunc(query, func(r rune) bool {
		return r == ' ' || r == ',' || r == '.' || r == '?' || r == '!' || r == '\'' || r == '"'
	})
	tokens := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if len(field) < 2 || matchStopwords[field] {
			continue
		}
		tokens = append(tokens, field)
	}
	return tokens
}

func distinctCategories(products []ProductInfo) []string {
	seen := make(map[string]bool)
	categories := make([]string, 0)
	for _, p := range products {
		category := strings.TrimSpace(p.Category)
		if category != "" && !seen[category] {
			seen[category] = true
			categories = append(categories, category)
		}
	}
	sort.Strings(categories)
	return categories
}

func joinProductNames(products []ProductInfo) string {
	names := make([]string, len(products))
	for i, p := range products {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

func summarizeProductNames(products []ProductInfo, limit int) string {
	names := make([]string, 0, len(products))
	for i, p := range products {
		if i >= limit {
			names = append(names, fmt.Sprintf("and %d more", len(products)-limit))
			break
		}
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

func unitOr(unit, fallback string) string {
	if strings.TrimSpace(unit) == "" {
		return fallback
	}
	return unit
}

func pluralize(unit string, count int64) string {
	unit = unitOr(unit, "unit")
	if count == 1 || strings.HasSuffix(unit, "s") {
		return unit
	}
	return unit + "s"
}

func money(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%sKSh %d.%02d", sign, cents/100, cents%100)
}

func parseDateRange(fromStr, toStr string) (time.Time, time.Time, error) {
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var from, to time.Time

	if fromStr != "" {
		parsed, err := time.Parse("2006-01-02", fromStr)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid date_from: %s", fromStr)
		}
		from = parsed
	} else {
		from = startOfDay.AddDate(0, -1, 0)
	}

	if toStr != "" {
		parsed, err := time.Parse("2006-01-02", toStr)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid date_to: %s", toStr)
		}
		to = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	} else {
		to = now
	}

	if from.After(to) {
		return time.Time{}, time.Time{}, fmt.Errorf("date_from is after date_to")
	}

	return from, to, nil
}

// granularityFor picks a bucket size that keeps a series readable for the span.
func granularityFor(from, to time.Time) string {
	days := int(to.Sub(from).Hours() / 24)
	switch {
	case days <= 14:
		return "day"
	case days <= 120:
		return "week"
	default:
		return "month"
	}
}

func (s *service) answerSalesTrend(businessID uuid.UUID, from, to time.Time) (*Preview, error) {
	granularity := granularityFor(from, to)
	series, err := s.salesTrend.SalesSeries(businessID, from, to, granularity)
	if err != nil {
		return nil, fmt.Errorf("failed to load sales trend: %w", err)
	}
	if len(series) == 0 {
		return answer(fmt.Sprintf("No sales data between %s and %s.", from.Format("2006-01-02"), to.Format("2006-01-02"))), nil
	}

	var totalRevenue, totalUnits, totalProfit int64
	for _, p := range series {
		totalRevenue += p.Revenue
		totalUnits += p.Units
		totalProfit += p.Profit
	}

	growth := ""
	if len(series) >= 2 {
		first, last := series[0], series[len(series)-1]
		growth = fmt.Sprintf("\nGrowth: revenue %+.1f%%, units %+.1f%% (%s → %s)",
			pctChange(first.Revenue, last.Revenue),
			pctChange(first.Units, last.Units),
			first.Period, last.Period,
		)
	}

	return answer(fmt.Sprintf(
		"Sales trend %s to %s (per %s):\nRevenue: %s\nUnits sold: %d\nProfit: %s\n%d data points.%s",
		from.Format("2006-01-02"), to.Format("2006-01-02"), granularity,
		money(totalRevenue), totalUnits, money(totalProfit), len(series), growth,
	)), nil
}

func (s *service) answerSalesComparison(businessID uuid.UUID, from, to time.Time) (*Preview, error) {
	duration := to.Sub(from)
	prevFrom := from.Add(-duration)
	prevTo := from.Add(-time.Second)

	comp, err := s.salesTrend.ComparePeriods(businessID, from, to, prevFrom, prevTo)
	if err != nil {
		return nil, fmt.Errorf("failed to compare periods: %w", err)
	}

	p1, p2 := comp.Period1, comp.Period2
	revChange := pctChange(p2.Revenue, p1.Revenue)
	unitChange := pctChange(p2.Units, p1.Units)
	profChange := pctChange(p2.Profit, p1.Profit)

	return answer(fmt.Sprintf(
		"Comparison: %s–%s vs %s–%s\nRevenue: %s → %s (%+.1f%%)\nUnits: %d → %d (%+.1f%%)\nProfit: %s → %s (%+.1f%%)\nMargin: %.1f%% → %.1f%%",
		from.Format("2006-01-02"), to.Format("2006-01-02"),
		prevFrom.Format("2006-01-02"), prevTo.Format("2006-01-02"),
		money(p2.Revenue), money(p1.Revenue), revChange,
		p2.Units, p1.Units, unitChange,
		money(p2.Profit), money(p1.Profit), profChange,
		p2.Margin, p1.Margin,
	)), nil
}

func pctChange(old, next int64) float64 {
	if old == 0 {
		if next == 0 {
			return 0
		}
		return 100
	}
	return float64(next-old) / float64(old) * 100
}

func (s *service) answerFinancialHealth(businessID uuid.UUID, from, to time.Time) (*Preview, error) {
	o, err := s.analytics.Overview(businessID, from, to)
	if err != nil {
		return nil, fmt.Errorf("failed to load overview: %w", err)
	}

	purchases, err := s.expenses.PurchaseTotal(businessID, from, to)
	if err != nil {
		return nil, fmt.Errorf("failed to load expenses: %w", err)
	}

	cashFlow := o.Revenue - purchases
	margin := 0.0
	if o.Revenue > 0 {
		margin = float64(o.Profit) / float64(o.Revenue) * 100
	}

	return answer(fmt.Sprintf(
		"Financial health %s to %s:\nRevenue: %s\nPurchases (expenses): %s\nGross profit: %s\nNet cash flow: %s\nGross margin: %.1f%%\nSales: %d\nUnits sold: %d",
		from.Format("2006-01-02"), to.Format("2006-01-02"),
		money(o.Revenue), money(purchases), money(o.Profit), money(cashFlow),
		margin, o.SaleCount, o.UnitsSold,
	)), nil
}

func (s *service) answerMargins(businessID uuid.UUID, from, to time.Time) (*Preview, error) {
	items, err := s.analytics.TopProducts(businessID, from, to, 20)
	if err != nil {
		return nil, fmt.Errorf("failed to load margin data: %w", err)
	}
	if len(items) == 0 {
		return answer(fmt.Sprintf("No sales data between %s and %s.", from.Format("2006-01-02"), to.Format("2006-01-02"))), nil
	}

	parts := make([]string, len(items))
	for i, p := range items {
		margin := 0.0
		revenue := p.Revenue
		if revenue > 0 {
			margin = float64(p.Profit) / float64(revenue) * 100
		}
		parts[i] = fmt.Sprintf("%s: %.1f%% (%s profit on %s revenue)", p.ProductName, margin, money(p.Profit), money(revenue))
	}
	return answer("Margins by product:\n" + strings.Join(parts, "\n")), nil
}

func (s *service) answerSupplierPerformance(businessID uuid.UUID, from, to time.Time, supplierName string, history []Message) (*Preview, error) {
	spend, err := s.expenses.PurchaseBySupplier(businessID, from, to)
	if err != nil {
		return nil, fmt.Errorf("failed to load supplier spend: %w", err)
	}

	if len(spend) == 0 {
		return answer(fmt.Sprintf("No supplier data between %s and %s.", from.Format("2006-01-02"), to.Format("2006-01-02"))), nil
	}

	if strings.TrimSpace(supplierName) == "" {
		names := make([]string, len(spend))
		for i, sp := range spend {
			names[i] = sp.SupplierName
		}
		supplierName = resolveFromHistory(history, names)
	}

	if strings.TrimSpace(supplierName) == "" {
		return answer("Supplier performance " + from.Format("2006-01-02") + " to " + to.Format("2006-01-02") + ":\n" + formatSupplierSpend(spend)), nil
	}

	var target *purchases.SupplierSpend
	query := strings.ToLower(strings.TrimSpace(supplierName))
	for i := range spend {
		if strings.EqualFold(spend[i].SupplierName, supplierName) || strings.Contains(strings.ToLower(spend[i].SupplierName), query) {
			target = &spend[i]
			break
		}
	}

	if target == nil {
		return answer(fmt.Sprintf("No supplier matched %q between %s and %s.\nSuppliers with activity:\n%s",
			supplierName, from.Format("2006-01-02"), to.Format("2006-01-02"), formatSupplierSpend(spend))), nil
	}

	return answer(fmt.Sprintf(
		"Supplier: %s (%s to %s)\nTotal spend: %s\nOrders: %d\nOn-time delivery: %.1f%%\nOutstanding balance: %s",
		target.SupplierName, from.Format("2006-01-02"), to.Format("2006-01-02"),
		money(target.Amount), target.OrderCount, target.OnTimeRate*100, money(target.Outstanding),
	)), nil
}

// formatSupplierSpend renders one line per supplier, ranked by spend.
func formatSupplierSpend(spend []purchases.SupplierSpend) string {
	lines := make([]string, len(spend))
	for i, s := range spend {
		lines[i] = fmt.Sprintf("%s: %s, %d orders, %.0f%% on-time, %s outstanding",
			s.SupplierName, money(s.Amount), s.OrderCount, s.OnTimeRate*100, money(s.Outstanding))
	}
	return strings.Join(lines, "\n")
}

func (s *service) answerSupplierSpend(businessID uuid.UUID, from, to time.Time, supplierName string, history []Message) (*Preview, error) {
	return s.answerSupplierPerformance(businessID, from, to, supplierName, history)
}

func (s *service) answerReceivablesAging(businessID uuid.UUID) (*Preview, error) {
	open, err := s.invoices.OpenInvoices(businessID)
	if err != nil {
		return nil, fmt.Errorf("failed to load open invoices: %w", err)
	}
	if len(open) == 0 {
		return answer("No outstanding receivables."), nil
	}

	now := time.Now()
	var a AgingSummary
	for _, inv := range open {
		a.TotalOutstanding += inv.Remaining
		a.InvoiceCount++
		days := int(now.Sub(inv.DueDate).Hours() / 24)
		switch {
		case days <= 0:
			a.Current += inv.Remaining
			a.CurrentCount++
		case days <= 30:
			a.Days1_30 += inv.Remaining
			a.Days1_30Count++
		case days <= 60:
			a.Days31_60 += inv.Remaining
			a.Days31_60Count++
		case days <= 90:
			a.Days61_90 += inv.Remaining
			a.Days61_90Count++
		default:
			a.Days90Plus += inv.Remaining
			a.Days90PlusCount++
		}
	}

	overdue := a.Days1_30 + a.Days31_60 + a.Days61_90 + a.Days90Plus
	overdueCount := a.Days1_30Count + a.Days31_60Count + a.Days61_90Count + a.Days90PlusCount
	collection := 0.0
	if a.TotalOutstanding > 0 {
		collection = float64(a.TotalOutstanding-overdue) / float64(a.TotalOutstanding) * 100
	}

	return answer(fmt.Sprintf(
		"Receivables aging (%d open invoice(s)):\n"+
			"Current (not yet due): %s across %d\n"+
			"1-30 days overdue: %s across %d\n"+
			"31-60 days overdue: %s across %d\n"+
			"61-90 days overdue: %s across %d\n"+
			"90+ days overdue: %s across %d\n"+
			"Overdue total: %s across %d\n"+
			"Outstanding total: %s\nOn-time share: %.1f%%",
		a.InvoiceCount,
		money(a.Current), a.CurrentCount,
		money(a.Days1_30), a.Days1_30Count,
		money(a.Days31_60), a.Days31_60Count,
		money(a.Days61_90), a.Days61_90Count,
		money(a.Days90Plus), a.Days90PlusCount,
		money(overdue), overdueCount,
		money(a.TotalOutstanding), collection,
	)), nil
}

func (s *service) answerForecast(businessID uuid.UUID, from, to time.Time) (*Preview, error) {
	series, err := s.salesTrend.SalesSeries(businessID, from, to, "day")
	if err != nil {
		return nil, fmt.Errorf("failed to load sales data for forecast: %w", err)
	}
	if len(series) < 7 {
		return answer("Need at least 7 days of sales data for a simple forecast."), nil
	}

	recent := series[len(series)-7:]
	var sumRevenue, sumUnits int64
	for _, p := range recent {
		sumRevenue += p.Revenue
		sumUnits += p.Units
	}
	avgRevenue := sumRevenue / 7
	avgUnits := sumUnits / 7

	nextWeekRevenue := avgRevenue * 7
	nextWeekUnits := avgUnits * 7

	return answer(fmt.Sprintf(
		"Simple 7-day forecast (based on last 7 days avg):\nExpected revenue: %s\nExpected units: %d\nDaily avg revenue: %s\nDaily avg units: %d",
		money(nextWeekRevenue), nextWeekUnits, money(avgRevenue), avgUnits,
	)), nil
}
