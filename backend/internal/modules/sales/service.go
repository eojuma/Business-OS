package sales

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/businessos/backend/internal/modules/pricing"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/businessos/backend/internal/shared/tax"
	"github.com/google/uuid"
	"gorm.io/gorm"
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

// PricingError carries one or more discount, promo or loyalty validation
// messages returned by the pricing engine.
type PricingError struct {
	Messages []string
}

func (e *PricingError) Error() string { return strings.Join(e.Messages, " ") }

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
	PromoCode      string
	LoyaltyPoints  int64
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
	Preview(input CreateSaleInput) (*pricing.Quote, error)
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
	pricing   pricing.Quoter
	publisher events.Publisher
}

func NewService(repo Repository, inventory InventoryMover, products ProductLookup, customers CustomerCharger, notifier LowStockNotifier, resolver CustomerResolver, quoter pricing.Quoter, publishers ...events.Publisher) Service {
	return &service{repo: repo, inventory: inventory, products: products, customers: customers, notifier: notifier, resolver: resolver, pricing: quoter, publisher: events.First(publishers...)}
}

func (s *service) publishSaleCreated(sale *Sale) {
	if sale == nil || sale.SaleType == SaleTypeQuotation {
		return
	}
	events.PublishBestEffort(s.publisher, events.Event{
		BusinessID: sale.BusinessID,
		Type:       events.TypeSaleCreated,
		Data: map[string]any{
			"sale_id":      sale.ID,
			"sale_type":    sale.SaleType,
			"customer_id":  sale.CustomerID,
			"location_id":  sale.LocationID,
			"total_amount": sale.TotalAmount,
			"tax_amount":   sale.TaxAmount,
			"discount":     sale.Discount,
			"created_at":   sale.CreatedAt,
		},
	})
}

// buildSaleLines prices each product line and snapshots its tax details. Tax is
// still computed on the pre-discount line amount, matching historical sales.
func (s *service) buildSaleLines(businessID uuid.UUID, items []SaleItemInput) ([]SaleLineItem, []pricing.LineInput, int64, error) {
	lineItems := make([]SaleLineItem, 0, len(items))
	pricingLines := make([]pricing.LineInput, 0, len(items))
	var total, taxTotal int64

	for _, item := range items {
		if item.Quantity <= 0 {
			return nil, nil, 0, ErrInvalidSaleItem
		}
		productPricing, err := s.products.GetPricing(businessID, item.ProductID)
		if err != nil {
			return nil, nil, 0, ErrProductNotFound
		}
		net, taxAmount, gross, err := tax.Line(productPricing.Price, item.Quantity, productPricing.TaxRateBps, productPricing.PriceIncludesTax)
		if err != nil {
			return nil, nil, 0, ErrInvalidSaleItem
		}
		if gross > (1<<63-1)-total || taxAmount > (1<<63-1)-taxTotal {
			return nil, nil, 0, ErrInvalidSaleItem
		}
		total += gross
		taxTotal += taxAmount

		lineItems = append(lineItems, SaleLineItem{
			ProductID:    item.ProductID,
			ProductName:  productPricing.Name,
			Quantity:     item.Quantity,
			UnitPrice:    productPricing.Price,
			UnitCost:     productPricing.CostPrice,
			Subtotal:     gross,
			TaxRateID:    productPricing.TaxRateID,
			TaxName:      productPricing.TaxName,
			TaxRateBps:   productPricing.TaxRateBps,
			TaxInclusive: productPricing.PriceIncludesTax,
			NetAmount:    net,
			TaxAmount:    taxAmount,
		})
		pricingLines = append(pricingLines, pricing.LineInput{
			ProductID: item.ProductID,
			Category:  productPricing.Category,
			Quantity:  item.Quantity,
			UnitPrice: productPricing.Price,
			Gross:     gross,
		})
	}
	return lineItems, pricingLines, taxTotal, nil
}

func (s *service) priceQuote(input CreateSaleInput, saleType SaleType, customerID *uuid.UUID, lines []pricing.LineInput, taxTotal int64) (pricing.Quote, error) {
	quoteInput := pricing.QuoteInput{
		BusinessID:     input.BusinessID,
		CustomerID:     customerID,
		Lines:          lines,
		SaleType:       string(saleType),
		ManualDiscount: input.Discount,
		PromoCode:      pricing.NormalizeCode(input.PromoCode),
		LoyaltyPoints:  input.LoyaltyPoints,
		Now:            time.Now().UTC(),
	}
	var quote pricing.Quote
	var err error
	if s.pricing != nil {
		quote, err = s.pricing.Quote(context.Background(), quoteInput)
	} else {
		quote = pricing.Evaluate(quoteInput, pricing.Context{Loyalty: pricing.DefaultLoyaltySettings(input.BusinessID)})
	}
	if err != nil {
		return pricing.Quote{}, err
	}
	quote.TaxAmount = taxTotal
	return quote, nil
}

func pricingFailure(quote pricing.Quote) error {
	if quote.Valid() {
		return nil
	}
	for _, message := range quote.Messages {
		if strings.HasPrefix(message, "Manual discount") {
			return ErrInvalidDiscount
		}
	}
	return &PricingError{Messages: quote.Messages}
}

func (s *service) Preview(input CreateSaleInput) (*pricing.Quote, error) {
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
	if saleType == SaleTypeCredit && input.CustomerID == nil {
		return nil, ErrCreditNeedsCustomer
	}
	_, pricingLines, taxTotal, err := s.buildSaleLines(input.BusinessID, input.Items)
	if err != nil {
		return nil, err
	}
	quote, err := s.priceQuote(input, saleType, input.CustomerID, pricingLines, taxTotal)
	if err != nil {
		return nil, err
	}
	return &quote, nil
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

	lineItems, pricingLines, taxTotal, err := s.buildSaleLines(input.BusinessID, input.Items)
	if err != nil {
		return nil, err
	}
	quote, err := s.priceQuote(input, saleType, customerID, pricingLines, taxTotal)
	if err != nil {
		return nil, err
	}
	if err := pricingFailure(quote); err != nil {
		return nil, err
	}

	for i := range lineItems {
		if i < len(quote.Lines) {
			lineItems[i].DiscountAmount = quote.Lines[i].Discount
			lineItems[i].DiscountRuleID = quote.Lines[i].RuleID
			lineItems[i].DiscountRuleName = quote.Lines[i].RuleName
		}
	}

	sale := &Sale{
		BusinessID:            input.BusinessID,
		CustomerID:            customerID,
		SaleType:              saleType,
		Discount:              quote.Discount,
		PromoCode:             quote.PromoCode,
		RuleDiscount:          quote.RuleDiscount,
		PromoDiscount:         quote.PromoDiscount,
		LoyaltyDiscount:       quote.LoyaltyDiscount,
		ManualDiscount:        quote.ManualDiscount,
		LoyaltyPointsRedeemed: quote.LoyaltyPointsRedeemed,
		LoyaltyPointsEarned:   quote.LoyaltyPointsEarned,
		TotalAmount:           quote.Total,
		TaxAmount:             taxTotal,
		Note:                  input.Note,
		InvoiceDueDate:        input.InvoiceDueDate,
		AllowCreditOverride:   input.OverrideCredit,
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

	var hook CommitHook
	if s.pricing != nil && saleType != SaleTypeQuotation {
		quoteCopy := quote
		hook = func(tx *gorm.DB, created *Sale) error {
			return s.pricing.CommitTx(tx, &pricing.CommitInput{
				BusinessID:            created.BusinessID,
				CustomerID:            created.CustomerID,
				SaleID:                created.ID,
				PromoID:               quoteCopy.PromoID,
				PromoCode:             quoteCopy.PromoCode,
				LoyaltyPointsRedeemed: quoteCopy.LoyaltyPointsRedeemed,
				LoyaltyPointsEarned:   quoteCopy.LoyaltyPointsEarned,
				TotalAmount:           created.TotalAmount,
			})
		}
	}

	if err := s.repo.CreateSale(sale, lineItems, s.inventory, s.customers, hook); err != nil {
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
	s.publishSaleCreated(sale)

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

	var hook CommitHook
	if s.pricing != nil {
		hook = func(tx *gorm.DB, converted *Sale) error {
			commit := pricing.CommitInput{
				BusinessID:  converted.BusinessID,
				CustomerID:  converted.CustomerID,
				SaleID:      converted.ID,
				TotalAmount: converted.TotalAmount,
				ComputeEarn: true,
			}
			if err := s.pricing.CommitTx(tx, &commit); err != nil {
				return err
			}
			converted.LoyaltyPointsEarned = commit.LoyaltyPointsEarned
			return nil
		}
	}

	sale, err := s.repo.ConvertQuotation(id, businessID, target, input.InvoiceDueDate, input.OverrideCredit, s.inventory, s.customers, hook)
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
	s.publishSaleCreated(sale)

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
