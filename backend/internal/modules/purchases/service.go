package purchases

import (
	"errors"
	"math"
	"time"

	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/businessos/backend/internal/shared/tax"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrPurchaseNotFound          = errors.New("purchase not found")
	ErrEmptyPurchase             = errors.New("a purchase must have at least one line item")
	ErrInvalidPurchaseItem       = errors.New("purchase quantities must be positive and costs cannot be negative")
	ErrInvalidAmountPaid         = errors.New("amount paid cannot be negative or exceed the purchase total")
	ErrAlreadyReceived           = errors.New("purchase has already been received")
	ErrInvalidReceiveQuantity    = errors.New("received and rejected quantities must be non-negative, not both zero, and not exceed the remaining quantity")
	ErrUnknownReceiveItem        = errors.New("purchase does not contain the requested product")
	ErrDuplicateReceiveItem      = errors.New("duplicate product in receive request")
	ErrNothingToReceive          = errors.New("purchase has no remaining items to receive")
	ErrPurchasePartiallyReceived = errors.New("purchase has received items and cannot be edited or deleted")
)

type ItemInput struct {
	ProductID          uuid.UUID
	Quantity, UnitCost int64
	Note               string
}
type CreateInput struct {
	BusinessID, SupplierID uuid.UUID
	LocationID             *uuid.UUID
	AmountPaid             int64
	Note                   string
	ExpectedAt             *time.Time
	TaxInclusive           bool
	Items                  []ItemInput
}

type UpdateInput struct {
	SupplierID   uuid.UUID
	LocationID   *uuid.UUID
	AmountPaid   int64
	Note         string
	ExpectedAt   *time.Time
	TaxInclusive bool
	Items        []ItemInput
}

type ReceiveItemInput struct {
	// ItemID identifies a specific purchase line. It takes precedence over
	// ProductID so duplicate-product lines keep their own quantity and cost.
	ItemID         *uuid.UUID
	ProductID      uuid.UUID
	ReceivedQty    int64
	DiscrepancyQty int64
}
type ReceiveInput struct {
	Items []ReceiveItemInput
}

type Service interface {
	Create(CreateInput) (*Purchase, error)
	Get(id, businessID uuid.UUID) (*Purchase, error)
	List(businessID uuid.UUID, supplierID *uuid.UUID) ([]Purchase, error)
	Receive(id, businessID uuid.UUID, input ReceiveInput) (*Purchase, error)
	ListPaginated(businessID uuid.UUID, page, limit int, status *string, supplierID *uuid.UUID, locationID *uuid.UUID, dateFrom *string, dateTo *string, poNumber *string) ([]Purchase, int64, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*Purchase, error)
	Delete(id, businessID uuid.UUID) error
}

type service struct {
	repo      Repository
	inventory InventoryReceiver
	suppliers SupplierCharger
	products  ProductCostUpdater
	publisher events.Publisher
}

func NewService(repo Repository, inventory InventoryReceiver, suppliers SupplierCharger, products ProductCostUpdater, publishers ...events.Publisher) Service {
	return &service{repo: repo, inventory: inventory, suppliers: suppliers, products: products, publisher: events.First(publishers...)}
}

// buildLineItems validates the requested quantities and computes tax-aware
// line amounts. Purchase unit costs are net by default; tax_inclusive means
// the entered unit cost already contains tax and the net cost is extracted.
func (s *service) buildLineItems(businessID uuid.UUID, inputs []ItemInput, taxInclusive bool) ([]PurchaseLineItem, int64, int64, error) {
	items := make([]PurchaseLineItem, 0, len(inputs))
	var total, taxTotal int64
	for _, item := range inputs {
		if item.Quantity <= 0 || item.UnitCost < 0 {
			return nil, 0, 0, ErrInvalidPurchaseItem
		}
		if item.UnitCost > 0 && item.Quantity > math.MaxInt64/item.UnitCost {
			return nil, 0, 0, ErrInvalidPurchaseItem
		}
		pricing, err := s.repo.GetProductPricing(businessID, item.ProductID)
		if err != nil {
			return nil, 0, 0, products.ErrProductNotFound
		}
		var net, taxAmount, gross, netUnitCost int64
		if taxInclusive {
			netUnitCost, _, _, err = tax.Line(item.UnitCost, 1, pricing.TaxRateBps, true)
			if err != nil {
				return nil, 0, 0, ErrInvalidPurchaseItem
			}
			gross = item.UnitCost * item.Quantity
			net = netUnitCost * item.Quantity
			taxAmount = gross - net
		} else {
			netUnitCost = item.UnitCost
			net, taxAmount, gross, err = tax.Line(item.UnitCost, item.Quantity, pricing.TaxRateBps, false)
			if err != nil {
				return nil, 0, 0, ErrInvalidPurchaseItem
			}
		}
		if gross > math.MaxInt64-total || taxAmount > math.MaxInt64-taxTotal {
			return nil, 0, 0, ErrInvalidPurchaseItem
		}
		total += gross
		taxTotal += taxAmount
		items = append(items, PurchaseLineItem{
			ProductID:    item.ProductID,
			Quantity:     item.Quantity,
			UnitCost:     item.UnitCost,
			NetUnitCost:  netUnitCost,
			Subtotal:     gross,
			TaxRateID:    pricing.TaxRateID,
			TaxName:      pricing.TaxName,
			TaxRateBps:   pricing.TaxRateBps,
			TaxInclusive: taxInclusive,
			NetAmount:    net,
			TaxAmount:    taxAmount,
			Note:         item.Note,
		})
	}
	return items, total, taxTotal, nil
}

func withholdingAmount(netTotal, rateBps int64) (int64, error) {
	if rateBps <= 0 || netTotal <= 0 {
		return 0, nil
	}
	_, amount, _, err := tax.Line(netTotal, 1, rateBps, false)
	return amount, err
}

func (s *service) Create(input CreateInput) (*Purchase, error) {
	if len(input.Items) == 0 {
		return nil, ErrEmptyPurchase
	}
	// Copy the optional expected date and per-line notes onto the persisted
	// purchase model; the repository stores them as-is.
	items, total, taxTotal, err := s.buildLineItems(input.BusinessID, input.Items, input.TaxInclusive)
	if err != nil {
		return nil, err
	}
	if input.AmountPaid < 0 || input.AmountPaid > total {
		return nil, ErrInvalidAmountPaid
	}
	withholdingRate, err := s.repo.DefaultWithholdingRate(input.BusinessID)
	if err != nil {
		return nil, err
	}
	withholding, err := withholdingAmount(total-taxTotal, withholdingRate)
	if err != nil {
		return nil, ErrInvalidPurchaseItem
	}
	purchase := &Purchase{BusinessID: input.BusinessID, SupplierID: input.SupplierID, Status: "draft", TotalAmount: total, TaxInclusive: input.TaxInclusive, TaxAmount: taxTotal, WithholdingRateBps: withholdingRate, WithholdingTaxAmount: withholding, AmountPaid: input.AmountPaid, Note: input.Note, ExpectedAt: input.ExpectedAt}
	if err := s.repo.Create(purchase, items); err != nil {
		return nil, err
	}
	return purchase, nil
}

func (s *service) Get(id, businessID uuid.UUID) (*Purchase, error) {
	p, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrPurchaseNotFound
	}
	return p, nil
}
func (s *service) List(businessID uuid.UUID, supplierID *uuid.UUID) ([]Purchase, error) {
	return s.repo.List(businessID, supplierID)
}

func (s *service) ListPaginated(businessID uuid.UUID, page, limit int, status *string, supplierID *uuid.UUID, locationID *uuid.UUID, dateFrom *string, dateTo *string, poNumber *string) ([]Purchase, int64, error) {
	return s.repo.ListPaginated(businessID, page, limit, status, supplierID, locationID, dateFrom, dateTo, poNumber)
}
func (s *service) Receive(id, businessID uuid.UUID, input ReceiveInput) (*Purchase, error) {
	p, err := s.repo.Receive(id, businessID, input.Items, s.inventory, s.suppliers, s.products)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	if p != nil {
		events.PublishBestEffort(s.publisher, events.Event{
			BusinessID: businessID,
			Type:       events.TypePurchaseReceived,
			Data: map[string]any{
				"purchase_id":  p.ID,
				"po_number":    p.PONumber,
				"supplier_id":  p.SupplierID,
				"location_id":  p.LocationID,
				"status":       p.Status,
				"total_amount": p.TotalAmount,
				"amount_paid":  p.AmountPaid,
				"received_at":  p.ReceivedAt,
			},
		})
	}
	return p, nil
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*Purchase, error) {
	if len(input.Items) == 0 {
		return nil, ErrEmptyPurchase
	}
	items, total, taxTotal, err := s.buildLineItems(businessID, input.Items, input.TaxInclusive)
	if err != nil {
		return nil, err
	}
	if input.AmountPaid < 0 || input.AmountPaid > total {
		return nil, ErrInvalidAmountPaid
	}
	withholdingRate, err := s.repo.DefaultWithholdingRate(businessID)
	if err != nil {
		return nil, err
	}
	withholding, err := withholdingAmount(total-taxTotal, withholdingRate)
	if err != nil {
		return nil, ErrInvalidPurchaseItem
	}
	purchase, err := s.repo.Update(id, businessID, input.SupplierID, input.LocationID, input.AmountPaid, input.Note, input.ExpectedAt, input.TaxInclusive, taxTotal, withholdingRate, withholding, items)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	return purchase, err
}

func (s *service) Delete(id, businessID uuid.UUID) error {
	err := s.repo.Delete(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrPurchaseNotFound
	}
	return err
}
