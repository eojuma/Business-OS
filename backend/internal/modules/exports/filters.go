package exports

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const dateOnlyFormat = "2006-01-02"

var (
	validSaleTypes    = map[string]bool{"cash": true, "credit": true, "quotation": true}
	validSaleStatuses = map[string]bool{"draft": true, "sent": true, "accepted": true, "expired": true}
	validStatuses     = map[string]bool{"draft": true, "received": true}
)

// ProductFilter narrows the product export.
type ProductFilter struct {
	Search string
}

// SalesFilter narrows the sales export.
type SalesFilter struct {
	From       *time.Time
	To         *time.Time
	CustomerID *uuid.UUID
	LocationID *uuid.UUID
	SaleType   string
	Status     string
}

// PurchaseFilter narrows the purchases export.
type PurchaseFilter struct {
	From       *time.Time
	To         *time.Time
	Status     string
	SupplierID *uuid.UUID
	LocationID *uuid.UUID
	PONumber   string
}

// CustomerFilter narrows the customers export.
type CustomerFilter struct {
	Search string
}

// SupplierFilter narrows the suppliers export.
type SupplierFilter struct {
	Search          string
	IncludeArchived bool
}

// ExpenseFilter narrows the expenses export.
type ExpenseFilter struct {
	From time.Time
	To   time.Time
}

func parseProductFilter(c *gin.Context) (ProductFilter, error) {
	return ProductFilter{Search: strings.TrimSpace(c.Query("search"))}, nil
}

func parseSalesFilter(c *gin.Context) (SalesFilter, error) {
	filter := SalesFilter{
		SaleType: strings.TrimSpace(c.Query("type")),
		Status:   strings.TrimSpace(c.Query("status")),
	}
	if filter.SaleType != "" && !validSaleTypes[filter.SaleType] {
		return SalesFilter{}, fmt.Errorf("invalid type")
	}
	if filter.Status != "" && !validSaleStatuses[filter.Status] {
		return SalesFilter{}, fmt.Errorf("invalid status")
	}

	var err error
	if filter.From, filter.To, err = parseRange(c.Query("date_from"), c.Query("date_to")); err != nil {
		return SalesFilter{}, err
	}
	if filter.CustomerID, err = parseOptionalUUID(c.Query("customer_id"), "customer_id"); err != nil {
		return SalesFilter{}, err
	}
	if filter.LocationID, err = parseOptionalUUID(c.Query("location_id"), "location_id"); err != nil {
		return SalesFilter{}, err
	}
	return filter, nil
}

func parsePurchaseFilter(c *gin.Context) (PurchaseFilter, error) {
	filter := PurchaseFilter{
		Status:   strings.TrimSpace(c.Query("status")),
		PONumber: strings.TrimSpace(c.Query("po_number")),
	}
	if filter.Status != "" && !validStatuses[filter.Status] {
		return PurchaseFilter{}, fmt.Errorf("invalid status")
	}

	var err error
	if filter.From, filter.To, err = parseRange(c.Query("date_from"), c.Query("date_to")); err != nil {
		return PurchaseFilter{}, err
	}
	if filter.SupplierID, err = parseOptionalUUID(c.Query("supplier_id"), "supplier_id"); err != nil {
		return PurchaseFilter{}, err
	}
	if filter.LocationID, err = parseOptionalUUID(c.Query("location_id"), "location_id"); err != nil {
		return PurchaseFilter{}, err
	}
	return filter, nil
}

func parseCustomerFilter(c *gin.Context) (CustomerFilter, error) {
	return CustomerFilter{Search: strings.TrimSpace(c.Query("search"))}, nil
}

func parseSupplierFilter(c *gin.Context) (SupplierFilter, error) {
	filter := SupplierFilter{Search: strings.TrimSpace(c.Query("search"))}
	if raw := c.Query("include_archived"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return SupplierFilter{}, fmt.Errorf("invalid include_archived")
		}
		filter.IncludeArchived = value
	}
	return filter, nil
}

func parseExpenseFilter(c *gin.Context, now time.Time) (ExpenseFilter, error) {
	// Match the finance list default: the last 30 days when no range is given.
	filter := ExpenseFilter{From: now.AddDate(0, 0, -30), To: now}

	if raw := c.Query("from"); raw != "" {
		from, parseErr := parseDate(raw, false)
		if parseErr != nil {
			return ExpenseFilter{}, fmt.Errorf("invalid from date, expected YYYY-MM-DD")
		}
		filter.From = from
	}
	if raw := c.Query("to"); raw != "" {
		to, parseErr := parseDate(raw, true)
		if parseErr != nil {
			return ExpenseFilter{}, fmt.Errorf("invalid to date, expected YYYY-MM-DD")
		}
		filter.To = to
	}
	if filter.From.After(filter.To) {
		return ExpenseFilter{}, errors.New("invalid date range")
	}
	return filter, nil
}

func parseOptionalUUID(raw, field string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s", field)
	}
	return &id, nil
}

func parseRange(fromRaw, toRaw string) (*time.Time, *time.Time, error) {
	var from, to *time.Time
	if raw := strings.TrimSpace(fromRaw); raw != "" {
		parsed, err := parseDate(raw, false)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid date_from")
		}
		from = &parsed
	}
	if raw := strings.TrimSpace(toRaw); raw != "" {
		parsed, err := parseDate(raw, true)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid date_to")
		}
		to = &parsed
	}
	if from != nil && to != nil && from.After(*to) {
		return nil, nil, fmt.Errorf("invalid date range")
	}
	return from, to, nil
}

// parseDate accepts an RFC3339 timestamp or a date-only value. A date-only end
// bound covers the whole UTC calendar day.
func parseDate(raw string, endOfDay bool) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed, nil
	}
	parsed, err := time.Parse(dateOnlyFormat, raw)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		return parsed.Add(24*time.Hour - time.Nanosecond), nil
	}
	return parsed, nil
}
