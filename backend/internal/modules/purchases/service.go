package purchases

import (
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type SupplierSpend struct {
	SupplierName string
	Amount       int64
	OrderCount   int64
	OnTimeRate   float64
	Outstanding  int64
}

var (
	ErrPurchaseNotFound          = errors.New("purchase not found")
	ErrEmptyPurchase             = errors.New("a purchase must have at least one line item")
	ErrInvalidPurchaseItem       = errors.New("purchase quantities must be positive and costs cannot be negative")
	ErrInvalidAmountPaid         = errors.New("amount paid cannot be negative or exceed the purchase total")
	ErrAlreadyReceived           = errors.New("purchase has already been received")
	ErrInvalidReceiveQuantity    = errors.New("received quantity must be positive and not exceed the remaining quantity")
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
	AmountPaid             int64
	Note                   string
	ExpectedAt             *time.Time
	Items                  []ItemInput
}

type UpdateInput struct {
	SupplierID uuid.UUID
	AmountPaid int64
	Note       string
	ExpectedAt *time.Time
	Items      []ItemInput
}

type ReceiveItemInput struct {
	// ItemID identifies a specific purchase line. It takes precedence over
	// ProductID so duplicate-product lines keep their own quantity and cost.
	ItemID      *uuid.UUID
	ProductID   uuid.UUID
	ReceivedQty int64
}
type ReceiveInput struct {
	Items []ReceiveItemInput
}

type Service interface {
	Create(CreateInput) (*Purchase, error)
	Get(id, businessID uuid.UUID) (*Purchase, error)
	List(businessID uuid.UUID, supplierID *uuid.UUID) ([]Purchase, error)
	Receive(id, businessID uuid.UUID, input ReceiveInput) (*Purchase, error)
	ListPaginated(businessID uuid.UUID, page, limit int, status *string, supplierID *uuid.UUID, dateFrom *string, dateTo *string, poNumber *string) ([]Purchase, int64, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*Purchase, error)
	Delete(id, businessID uuid.UUID) error
	PurchaseTotal(businessID uuid.UUID, from, to time.Time) (int64, error)
	PurchaseBySupplier(businessID uuid.UUID, from, to time.Time) ([]SupplierSpend, error)
	OnTimeDeliveryRate(businessID uuid.UUID, supplierID *uuid.UUID, from, to time.Time) (float64, error)
}

type service struct {
	repo      Repository
	inventory InventoryReceiver
	suppliers SupplierCharger
	products  ProductCostUpdater
}

func NewService(repo Repository, inventory InventoryReceiver, suppliers SupplierCharger, products ProductCostUpdater) Service {
	return &service{repo: repo, inventory: inventory, suppliers: suppliers, products: products}
}

// buildLineItems validates the requested quantities and computes the line
// subtotals and purchase total, rejecting values that would overflow int64.
func buildLineItems(inputs []ItemInput) ([]PurchaseLineItem, int64, error) {
	items := make([]PurchaseLineItem, 0, len(inputs))
	var total int64
	for _, item := range inputs {
		if item.Quantity <= 0 || item.UnitCost < 0 {
			return nil, 0, ErrInvalidPurchaseItem
		}
		if item.UnitCost > 0 && item.Quantity > math.MaxInt64/item.UnitCost {
			return nil, 0, ErrInvalidPurchaseItem
		}
		subtotal := item.Quantity * item.UnitCost
		if subtotal > math.MaxInt64-total {
			return nil, 0, ErrInvalidPurchaseItem
		}
		total += subtotal
		items = append(items, PurchaseLineItem{ProductID: item.ProductID, Quantity: item.Quantity, UnitCost: item.UnitCost, Subtotal: subtotal, Note: item.Note})
	}
	return items, total, nil
}

func (s *service) Create(input CreateInput) (*Purchase, error) {
	if len(input.Items) == 0 {
		return nil, ErrEmptyPurchase
	}
	// Copy the optional expected date and per-line notes onto the persisted
	// purchase model; the repository stores them as-is.
	items, total, err := buildLineItems(input.Items)
	if err != nil {
		return nil, err
	}
	if input.AmountPaid < 0 || input.AmountPaid > total {
		return nil, ErrInvalidAmountPaid
	}
	purchase := &Purchase{BusinessID: input.BusinessID, SupplierID: input.SupplierID, Status: "draft", TotalAmount: total, AmountPaid: input.AmountPaid, Note: input.Note, ExpectedAt: input.ExpectedAt}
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

func (s *service) ListPaginated(businessID uuid.UUID, page, limit int, status *string, supplierID *uuid.UUID, dateFrom *string, dateTo *string, poNumber *string) ([]Purchase, int64, error) {
	return s.repo.ListPaginated(businessID, page, limit, status, supplierID, dateFrom, dateTo, poNumber)
}
func (s *service) Receive(id, businessID uuid.UUID, input ReceiveInput) (*Purchase, error) {
	p, err := s.repo.Receive(id, businessID, input.Items, s.inventory, s.suppliers, s.products)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPurchaseNotFound
	}
	return p, err
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*Purchase, error) {
	if len(input.Items) == 0 {
		return nil, ErrEmptyPurchase
	}
	items, total, err := buildLineItems(input.Items)
	if err != nil {
		return nil, err
	}
	if input.AmountPaid < 0 || input.AmountPaid > total {
		return nil, ErrInvalidAmountPaid
	}
	purchase, err := s.repo.Update(id, businessID, input.SupplierID, input.AmountPaid, input.Note, input.ExpectedAt, items)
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

func (s *service) PurchaseTotal(businessID uuid.UUID, from, to time.Time) (int64, error) {
	return s.repo.PurchaseTotal(businessID, from, to)
}

func (s *service) PurchaseBySupplier(businessID uuid.UUID, from, to time.Time) ([]SupplierSpend, error) {
	return s.repo.PurchaseBySupplier(businessID, from, to)
}

func (s *service) OnTimeDeliveryRate(businessID uuid.UUID, supplierID *uuid.UUID, from, to time.Time) (float64, error) {
	return s.repo.OnTimeDeliveryRate(businessID, supplierID, from, to)
}
