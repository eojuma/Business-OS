package sales

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/tax"
	"github.com/google/uuid"
)

var (
	ErrEmptySale                = errors.New("a sale must have at least one line item")
	ErrProductNotFound          = errors.New("one or more products not found")
	ErrInsufficientStock        = errors.New("insufficient stock for this sale")
	ErrCreditLimitExceeded      = errors.New("this sale would exceed the customer's credit limit")
	ErrCreditHold               = errors.New("the customer is on credit hold")
	ErrInvalidSaleItem          = errors.New("sale quantities must be positive")
	ErrInvalidDiscount          = errors.New("discount cannot be negative or exceed the sale subtotal")
	ErrInvalidSaleType          = errors.New("sale_type must be cash, credit or quotation")
	ErrCreditNeedsCustomer      = errors.New("a credit sale requires a customer")
	ErrCustomerResolveFailed    = errors.New("failed to save the walk-in customer details")
	ErrQuotationNotFound        = errors.New("quotation not found")
	ErrAlreadyConverted         = errors.New("this quotation has already been converted")
	ErrQuotationExpired         = errors.New("this quotation has expired and cannot be converted")
	ErrInvalidStatusTransition  = errors.New("invalid quotation status transition")
	ErrNotAQuotation            = errors.New("this sale is not a quotation")
	ErrInvalidStatusFilter      = errors.New("status must be draft, sent, accepted or expired")
	ErrNotReturnableSale        = errors.New("this sale cannot be returned")
	ErrReturnNotFound           = errors.New("return not found")
	ErrInvalidReturnItem        = errors.New("returns must reference sale lines with a positive quantity")
	ErrOverReturn               = errors.New("return quantity exceeds the amount still returnable")
	ErrCreditNoteExceedsBalance = errors.New("credit note exceeds the customer's outstanding balance; use a cash refund for the remainder")
	ErrInvalidRefundMethod      = errors.New("refund_method must be cash or credit_note")
)

type ProductLookup interface {
	GetPricing(businessID, productID uuid.UUID) (products.Pricing, error)
}

type SaleItemInput struct {
	ProductID uuid.UUID
	Quantity  int64
}

// WalkInCustomerInput carries the details a cashier captures for a customer
// who is not yet on file. It is turned into a real customer record so the
// business can follow up later.
type WalkInCustomerInput struct {
	Name  string
	Phone string
	Email string
}

type CreateSaleInput struct {
	BusinessID     uuid.UUID
	CustomerID     *uuid.UUID
	LocationID     *uuid.UUID
	WalkIn         *WalkInCustomerInput
	SaleType       SaleType
	Discount       int64
	Note           string
	InvoiceDueDate *time.Time
	ValidUntil     *time.Time // quotations only
	OverrideCredit bool       // bypass credit limit/hold for a credit sale
	Items          []SaleItemInput
}

// ConvertInput selects the target of a quotation conversion. Empty SaleType
// defaults to a credit sale.
type ConvertInput struct {
	SaleType       SaleType
	InvoiceDueDate *time.Time
	OverrideCredit bool
}

// ReturnLineInput selects a sale line and quantity to return.
type ReturnLineInput struct {
	SaleLineItemID uuid.UUID
	Quantity       int64
}

// CreateReturnInput describes a customer return. Restock defaults to true.
type CreateReturnInput struct {
	RefundMethod RefundMethod
	Restock      bool
	Note         string
	Items        []ReturnLineInput
}

// ListFilter narrows the sale list. Status matches the effective status, so
// "expired" selects draft/sent quotations past their validity date.
type ListFilter struct {
	SaleType   SaleType
	Status     QuotationStatus
	LocationID *uuid.UUID
}

type Service interface {
	CreateSale(input CreateSaleInput) (*Sale, error)
	Get(id, businessID uuid.UUID) (*Sale, error)
	List(businessID uuid.UUID, filter ListFilter) ([]Sale, error)
	ConvertQuotation(id, businessID uuid.UUID, input ConvertInput) (*Sale, error)
	UpdateQuotationStatus(id, businessID uuid.UUID, status QuotationStatus) (*Sale, error)
	CreateReturn(saleID, businessID uuid.UUID, input CreateReturnInput) (*Return, error)
	ListReturns(businessID uuid.UUID, saleID *uuid.UUID) ([]Return, error)
	GetReturn(id, businessID uuid.UUID) (*Return, error)
}

// LowStockNotifier is the narrow hook sales needs from the notifications
// module. Satisfied by the notifications generator, wired in routes.go.
type LowStockNotifier interface {
	NotifyProductLowStock(businessID, locationID, productID uuid.UUID) error
}

// CustomerResolver is the narrow hook sales needs from the customers module
// to persist walk-in details. Satisfied by an adapter over customers.Service.
type CustomerResolver interface {
	ResolveWalkIn(businessID uuid.UUID, name, phone, email string) (uuid.UUID, error)
}

type service struct {
	repo      Repository
	inventory InventoryMover
	products  ProductLookup
	customers CustomerCharger
	notifier  LowStockNotifier
	resolver  CustomerResolver
}

func NewService(repo Repository, inventory InventoryMover, products ProductLookup, customers CustomerCharger, notifier LowStockNotifier, resolver CustomerResolver) Service {
	return &service{repo: repo, inventory: inventory, products: products, customers: customers, notifier: notifier, resolver: resolver}
}

func (s *service) CreateSale(input CreateSaleInput) (*Sale, error) {
	if len(input.Items) == 0 {
		return nil, ErrEmptySale
	}

	saleType := input.SaleType
	if saleType == "" {
		saleType = SaleTypeCash
	}
	if !saleType.Valid() {
		return nil, ErrInvalidSaleType
	}

	// A cashier may capture walk-in details instead of picking an existing
	// customer. Persist them so the business can follow up, then treat the
	// resulting record as the sale's customer.
	customerID := input.CustomerID
	if customerID == nil && input.WalkIn != nil {
		name := strings.TrimSpace(input.WalkIn.Name)
		phone := strings.TrimSpace(input.WalkIn.Phone)
		email := strings.TrimSpace(input.WalkIn.Email)
		if name != "" || phone != "" {
			if s.resolver == nil {
				return nil, ErrCustomerResolveFailed
			}
			resolved, err := s.resolver.ResolveWalkIn(input.BusinessID, name, phone, email)
			if err != nil {
				return nil, ErrCustomerResolveFailed
			}
			customerID = &resolved
		}
	}

	if saleType == SaleTypeCredit && customerID == nil {
		return nil, ErrCreditNeedsCustomer
	}

	sale := &Sale{
		BusinessID:          input.BusinessID,
		CustomerID:          customerID,
		SaleType:            saleType,
		Discount:            input.Discount,
		Note:                input.Note,
		InvoiceDueDate:      input.InvoiceDueDate,
		AllowCreditOverride: input.OverrideCredit,
	}
	if saleType == SaleTypeQuotation {
		status := QuotationDraft
		sale.Status = &status
		validUntil := time.Now().AddDate(0, 0, 14)
		if input.ValidUntil != nil {
			validUntil = *input.ValidUntil
		}
		sale.ValidUntil = &validUntil
	}

	lineItems := make([]SaleLineItem, 0, len(input.Items))
	var total, taxTotal int64

	for _, item := range input.Items {
		if item.Quantity <= 0 {
			return nil, ErrInvalidSaleItem
		}
		pricing, err := s.products.GetPricing(input.BusinessID, item.ProductID)
		if err != nil {
			return nil, ErrProductNotFound
		}
		net, taxAmount, gross, err := tax.Line(pricing.Price, item.Quantity, pricing.TaxRateBps, pricing.PriceIncludesTax)
		if err != nil {
			return nil, ErrInvalidSaleItem
		}
		if gross > (1<<63-1)-total || taxAmount > (1<<63-1)-taxTotal {
			return nil, ErrInvalidSaleItem
		}
		total += gross
		taxTotal += taxAmount

		lineItems = append(lineItems, SaleLineItem{
			ProductID:    item.ProductID,
			ProductName:  pricing.Name,
			Quantity:     item.Quantity,
			UnitPrice:    pricing.Price,
			UnitCost:     pricing.CostPrice,
			Subtotal:     gross,
			TaxRateID:    pricing.TaxRateID,
			TaxName:      pricing.TaxName,
			TaxRateBps:   pricing.TaxRateBps,
			TaxInclusive: pricing.PriceIncludesTax,
			NetAmount:    net,
			TaxAmount:    taxAmount,
		})
	}

	if input.Discount < 0 || input.Discount > total {
		return nil, ErrInvalidDiscount
	}
	sale.TotalAmount = total - input.Discount
	sale.TaxAmount = taxTotal

	if err := s.repo.CreateSale(sale, lineItems, s.inventory, s.customers); err != nil {
		if errors.Is(err, ErrInsufficientStock) {
			return nil, ErrInsufficientStock
		}
		if errors.Is(err, ErrCreditLimitExceeded) {
			return nil, ErrCreditLimitExceeded
		}
		return nil, err
	}

	// Return the line items with the sale so the receipt can render them
	// without a second round trip.
	sale.LineItems = lineItems

	// A completed cash or credit sale may have pushed products to low stock.
	// Alert right away rather than waiting for the scheduled sweep. A
	// quotation moves no stock, so it is skipped. Best effort only.
	if s.notifier != nil && saleType != SaleTypeQuotation {
		for _, item := range input.Items {
			if nerr := s.notifier.NotifyProductLowStock(input.BusinessID, sale.LocationID, item.ProductID); nerr != nil {
				log.Printf("sales: low-stock notification failed: %v", nerr)
			}
		}
	}

	return sale, nil
}

func (s *service) Get(id, businessID uuid.UUID) (*Sale, error) {
	return s.repo.FindByID(id, businessID)
}

func (s *service) List(businessID uuid.UUID, filter ListFilter) ([]Sale, error) {
	if filter.SaleType != "" && !filter.SaleType.Valid() {
		return nil, ErrInvalidSaleType
	}
	if filter.Status != "" {
		switch filter.Status {
		case QuotationDraft, QuotationSent, QuotationAccepted, QuotationExpired:
		default:
			return nil, ErrInvalidStatusFilter
		}
	}
	return s.repo.List(businessID, filter)
}

// ConvertQuotation turns an accepted/draft/sent quotation into a real sale and
// invoice, preserving the quotation's line items, prices and discount. The
// conversion is atomic and marks the quotation accepted with a back-reference.
func (s *service) ConvertQuotation(id, businessID uuid.UUID, input ConvertInput) (*Sale, error) {
	target := input.SaleType
	if target == "" {
		target = SaleTypeCredit
	}
	if target != SaleTypeCash && target != SaleTypeCredit {
		return nil, ErrInvalidSaleType
	}

	sale, err := s.repo.ConvertQuotation(id, businessID, target, input.InvoiceDueDate, input.OverrideCredit, s.inventory, s.customers)
	if err != nil {
		return nil, err
	}

	if s.notifier != nil && sale != nil {
		for _, item := range sale.LineItems {
			if nerr := s.notifier.NotifyProductLowStock(businessID, sale.LocationID, item.ProductID); nerr != nil {
				log.Printf("sales: low-stock notification failed: %v", nerr)
			}
		}
	}

	return sale, nil
}

// UpdateQuotationStatus moves a quotation through draft -> sent -> accepted.
// Conversion is the only way to reach a converted/child sale.
func (s *service) UpdateQuotationStatus(id, businessID uuid.UUID, status QuotationStatus) (*Sale, error) {
	if status != QuotationDraft && status != QuotationSent && status != QuotationAccepted {
		return nil, ErrInvalidStatusTransition
	}
	return s.repo.UpdateQuotationStatus(id, businessID, status)
}

// CreateReturn records a completed customer return against a sale. Amounts are
// computed from the underlying lines inside the repository transaction so the
// refund is always consistent with what was sold.
func (s *service) CreateReturn(saleID, businessID uuid.UUID, input CreateReturnInput) (*Return, error) {
	if !input.RefundMethod.Valid() {
		return nil, ErrInvalidRefundMethod
	}
	if len(input.Items) == 0 {
		return nil, ErrInvalidReturnItem
	}
	ret := &Return{
		BusinessID:   businessID,
		SaleID:       saleID,
		RefundMethod: input.RefundMethod,
		Restock:      input.Restock,
		Note:         input.Note,
	}
	if err := s.repo.CreateReturn(ret, input.Items, s.inventory, s.customers); err != nil {
		return nil, err
	}
	return ret, nil
}

func (s *service) ListReturns(businessID uuid.UUID, saleID *uuid.UUID) ([]Return, error) {
	return s.repo.ListReturns(businessID, saleID)
}

func (s *service) GetReturn(id, businessID uuid.UUID) (*Return, error) {
	return s.repo.GetReturn(id, businessID)
}
