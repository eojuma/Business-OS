package exports

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/businessos/backend/internal/shared/csvexport"
	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Handler serves streaming CSV exports.
type Handler struct {
	repo Repository
	now  func() time.Time
}

// headerCreatedAt and headerCurrency keep repeated column labels in one place.
const (
	headerCreatedAt = "created_at"
	headerCurrency  = "currency"
)

// NewHandler creates an exports handler.
func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo, now: time.Now}
}

// ExportProducts streams the product catalogue.
func (h *Handler) ExportProducts(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	filter, err := parseProductFilter(c)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	currency, ok := h.currency(c, businessID, "products")
	if !ok {
		return
	}

	header := []string{
		"id", "name", "category", "unit", "price", "cost_price", "sku", "barcode",
		"supplier_name", "reorder_point", "reorder_quantity", "tax_name",
		"tax_rate_bps", "price_includes_tax", headerCreatedAt, "updated_at", headerCurrency,
	}
	streamCSV(c, "products", header, func(emit func(ProductRow) error) error {
		return h.repo.StreamProducts(c.Request.Context(), businessID, filter, emit)
	}, func(row ProductRow) []string {
		return []string{
			row.ID.String(), row.Name, row.Category, row.Unit, money(row.Price), money(row.CostPrice),
			row.SKU, row.Barcode, row.SupplierName, formatIntPtr(row.ReorderPoint), formatIntPtr(row.ReorderQuantity),
			row.TaxName, strconv.FormatInt(row.TaxRateBps, 10), strconv.FormatBool(row.PriceIncludesTax),
			formatTime(row.CreatedAt), formatTime(row.UpdatedAt), currency,
		}
	})
}

// ExportSales streams completed sales and quotations.
func (h *Handler) ExportSales(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	filter, err := parseSalesFilter(c)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	currency, ok := h.currency(c, businessID, "sales")
	if !ok {
		return
	}

	header := []string{
		"id", headerCreatedAt, "sale_type", "status", "valid_until", "invoice_number",
		"customer_name", "customer_phone", "location_name", "total_amount",
		"tax_amount", "discount", "promo_code", "rule_discount", "promo_discount",
		"loyalty_discount", "manual_discount", "loyalty_points_redeemed",
		"loyalty_points_earned", "note", headerCurrency,
	}
	streamCSV(c, "sales", header, func(emit func(SaleRow) error) error {
		return h.repo.StreamSales(c.Request.Context(), businessID, filter, emit)
	}, func(row SaleRow) []string {
		return []string{
			row.ID.String(), formatTime(row.CreatedAt), row.SaleType, row.Status,
			formatTimePtr(row.ValidUntil), row.InvoiceNumber, row.CustomerName, row.CustomerPhone,
			row.LocationName, money(row.TotalAmount), money(row.TaxAmount), money(row.Discount),
			row.PromoCode, money(row.RuleDiscount), money(row.PromoDiscount),
			money(row.LoyaltyDiscount), money(row.ManualDiscount),
			strconv.FormatInt(row.LoyaltyPointsRedeemed, 10),
			strconv.FormatInt(row.LoyaltyPointsEarned, 10),
			row.Note, currency,
		}
	})
}

// ExportPurchases streams purchase orders.
func (h *Handler) ExportPurchases(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	filter, err := parsePurchaseFilter(c)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	currency, ok := h.currency(c, businessID, "purchases")
	if !ok {
		return
	}

	header := []string{
		"id", "po_number", headerCreatedAt, "location_name", "supplier_name", "status",
		"source", "total_amount", "tax_amount", "withholding_tax_amount", "amount_paid",
		"expected_at", "due_date", "received_at", "note", headerCurrency,
	}
	streamCSV(c, "purchases", header, func(emit func(PurchaseRow) error) error {
		return h.repo.StreamPurchases(c.Request.Context(), businessID, filter, emit)
	}, func(row PurchaseRow) []string {
		return []string{
			row.ID.String(), row.PONumber, formatTime(row.CreatedAt), row.LocationName,
			row.SupplierName, row.Status, row.Source, money(row.TotalAmount), money(row.TaxAmount),
			money(row.WithholdingTaxAmount), money(row.AmountPaid), formatTimePtr(row.ExpectedAt),
			formatTimePtr(row.DueDate), formatTimePtr(row.ReceivedAt), row.Note, currency,
		}
	})
}

// ExportCustomers streams customer profiles.
func (h *Handler) ExportCustomers(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	filter, err := parseCustomerFilter(c)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	currency, ok := h.currency(c, businessID, "customers")
	if !ok {
		return
	}

	header := []string{
		"id", "name", "phone", "email", "balance", "credit_limit", "credit_hold",
		"reminders_opt_out", headerCreatedAt, "updated_at", headerCurrency,
	}
	streamCSV(c, "customers", header, func(emit func(CustomerRow) error) error {
		return h.repo.StreamCustomers(c.Request.Context(), businessID, filter, emit)
	}, func(row CustomerRow) []string {
		return []string{
			row.ID.String(), row.Name, row.Phone, row.Email, money(row.Balance),
			money(row.CreditLimit), strconv.FormatBool(row.CreditHold),
			strconv.FormatBool(row.RemindersOptOut), formatTime(row.CreatedAt),
			formatTime(row.UpdatedAt), currency,
		}
	})
}

// ExportSuppliers streams supplier profiles.
func (h *Handler) ExportSuppliers(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	filter, err := parseSupplierFilter(c)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	currency, ok := h.currency(c, businessID, "suppliers")
	if !ok {
		return
	}

	header := []string{
		"id", "name", "phone", "email", "address", "outstanding_balance",
		"payment_terms", "due_date", "last_received_at", "quality_rating",
		"quality_note", "archived", headerCreatedAt, "updated_at", headerCurrency,
	}
	streamCSV(c, "suppliers", header, func(emit func(SupplierRow) error) error {
		return h.repo.StreamSuppliers(c.Request.Context(), businessID, filter, emit)
	}, func(row SupplierRow) []string {
		return []string{
			row.ID.String(), row.Name, row.Phone, row.Email, row.Address,
			money(row.OutstandingBalance), row.PaymentTerms, formatTimePtr(row.DueDate),
			formatTimePtr(row.LastReceivedAt), formatIntPtrSmall(row.QualityRating),
			row.QualityNote, strconv.FormatBool(row.DeletedAt != nil),
			formatTime(row.CreatedAt), formatTime(row.UpdatedAt), currency,
		}
	})
}

// ExportExpenses streams operating expenses.
func (h *Handler) ExportExpenses(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	filter, err := parseExpenseFilter(c, h.now())
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	currency, ok := h.currency(c, businessID, "expenses")
	if !ok {
		return
	}

	header := []string{
		"id", "incurred_at", "category", "description", "amount", headerCreatedAt, headerCurrency,
	}
	streamCSV(c, "expenses", header, func(emit func(ExpenseRow) error) error {
		return h.repo.StreamExpenses(c.Request.Context(), businessID, filter, emit)
	}, func(row ExpenseRow) []string {
		return []string{
			row.ID.String(), formatTime(row.IncurredAt), row.Category, row.Description,
			money(row.Amount), formatTime(row.CreatedAt), currency,
		}
	})
}

func (h *Handler) currency(c *gin.Context, businessID uuid.UUID, entity string) (string, bool) {
	currency, err := h.repo.Currency(c.Request.Context(), businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to export "+entity)
		return "", false
	}
	if currency == "" {
		currency = "KES"
	}
	return currency, true
}

// streamCSV defers starting the response until the first row (or the end of an
// empty stream), so a query error can still return a JSON 500 instead of an
// empty CSV file.
func streamCSV[T any](c *gin.Context, entity string, header []string, stream func(func(T) error) error, cells func(T) []string) {
	writer := csvexport.New(c.Writer)
	started := false
	rows := 0

	start := func() error {
		if started {
			return nil
		}
		c.Header("Content-Type", "text/csv; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.csv"`, entity, time.Now().UTC().Format("2006-01-02")))
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		started = true
		return writer.WriteHeader(header)
	}

	err := stream(func(row T) error {
		if err := start(); err != nil {
			return err
		}
		if err := writer.WriteRow(cells(row)); err != nil {
			return err
		}
		rows++
		if rows%200 == 0 {
			if err := writer.Flush(); err != nil {
				return err
			}
			c.Writer.Flush()
		}
		return nil
	})
	if err == nil && !started {
		err = start()
	}
	if err == nil {
		err = writer.Flush()
		if err == nil {
			c.Writer.Flush()
		}
	}
	if err != nil {
		if !started {
			response.Error(c, http.StatusInternalServerError, "failed to export "+entity)
			return
		}
		_ = c.Error(err)
	}
}

func money(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return sign + fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}

func formatTimePtr(value *time.Time) string {
	if value == nil {
		return ""
	}
	return formatTime(*value)
}

func formatIntPtr(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func formatIntPtrSmall(value *int) string {
	if value == nil {
		return ""
	}
	return strconv.Itoa(*value)
}
