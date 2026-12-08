package inventory

import (
	"errors"
	"log"

	"github.com/businessos/backend/internal/modules/locations"
	"github.com/google/uuid"
)

var (
	ErrInsufficientStock = errors.New("insufficient stock for this movement")
	ErrProductNotFound   = errors.New("product not found in inventory")
	ErrInvalidTransfer   = errors.New("invalid stock transfer")
)

type LowStockNotifier interface {
	NotifyProductLowStock(businessID, locationID, productID uuid.UUID) error
}

type RecordMovementInput struct {
	BusinessID uuid.UUID
	LocationID *uuid.UUID
	ProductID  uuid.UUID
	Type       MovementType
	Direction  MovementDirection
	Quantity   int64
	Note       string
}

type TransferRequest struct {
	BusinessID     uuid.UUID
	FromLocationID uuid.UUID
	ToLocationID   uuid.UUID
	Note           string
	CreatedBy      *uuid.UUID
	Items          []TransferItemInput
}

type Service interface {
	RecordMovement(input RecordMovementInput) (*StockLevel, *StockMovement, error)
	GetStockLevel(productID, businessID uuid.UUID, locationID *uuid.UUID) (*StockLevel, error)
	ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error)
	ListLowStock(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error)
	ListMovements(productID, businessID uuid.UUID, locationID *uuid.UUID) ([]StockMovement, error)
	Transfer(input TransferRequest) (*StockTransfer, error)
}

type service struct {
	repo      Repository
	locations locations.Repository
	notifier  LowStockNotifier
}

func NewService(repo Repository, locationRepo locations.Repository, notifier LowStockNotifier) Service {
	return &service{repo: repo, locations: locationRepo, notifier: notifier}
}

func (s *service) resolve(businessID uuid.UUID, locationID *uuid.UUID) (uuid.UUID, error) {
	if s.locations == nil {
		return uuid.Nil, locations.ErrLocationNotFound
	}
	return s.locations.Resolve(businessID, locationID)
}

func (s *service) RecordMovement(input RecordMovementInput) (*StockLevel, *StockMovement, error) {
	locationID, err := s.resolve(input.BusinessID, input.LocationID)
	if err != nil {
		return nil, nil, err
	}
	direction := input.Direction
	if direction != DirectionOut {
		direction = DirectionIn
	}
	signed := SignedQuantity(input.Type, direction, input.Quantity)
	if signed < 0 {
		current, err := s.repo.GetStockLevel(input.ProductID, input.BusinessID, locationID)
		currentQty := int64(0)
		if err == nil {
			currentQty = current.Quantity
		}
		if currentQty+signed < 0 {
			return nil, nil, ErrInsufficientStock
		}
	}
	movement := &StockMovement{BusinessID: input.BusinessID, LocationID: locationID, ProductID: input.ProductID, Type: input.Type, Quantity: input.Quantity, Note: input.Note}
	level, err := s.repo.RecordMovement(movement, direction)
	if err != nil {
		return nil, nil, err
	}
	if s.notifier != nil {
		if nerr := s.notifier.NotifyProductLowStock(input.BusinessID, locationID, input.ProductID); nerr != nil {
			log.Printf("inventory: low-stock notification failed: %v", nerr)
		}
	}
	return level, movement, nil
}

func (s *service) GetStockLevel(productID, businessID uuid.UUID, locationID *uuid.UUID) (*StockLevel, error) {
	resolved, err := s.resolve(businessID, locationID)
	if err != nil {
		return nil, err
	}
	level, err := s.repo.GetStockLevel(productID, businessID, resolved)
	if err != nil {
		return nil, ErrProductNotFound
	}
	return level, nil
}

func (s *service) ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error) {
	if locationID == nil {
		return s.repo.ListStockLevels(businessID, nil)
	}
	resolved, err := s.resolve(businessID, locationID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListStockLevels(businessID, &resolved)
}

func (s *service) ListLowStock(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error) {
	if locationID == nil {
		return s.repo.ListLowStock(businessID, nil)
	}
	resolved, err := s.resolve(businessID, locationID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListLowStock(businessID, &resolved)
}

func (s *service) ListMovements(productID, businessID uuid.UUID, locationID *uuid.UUID) ([]StockMovement, error) {
	if locationID == nil {
		return s.repo.ListMovements(productID, businessID, nil)
	}
	resolved, err := s.resolve(businessID, locationID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListMovements(productID, businessID, &resolved)
}

func (s *service) Transfer(input TransferRequest) (*StockTransfer, error) {
	if input.FromLocationID == input.ToLocationID {
		return nil, ErrInvalidTransfer
	}
	from, err := s.locations.Resolve(input.BusinessID, &input.FromLocationID)
	if err != nil {
		return nil, err
	}
	to, err := s.locations.Resolve(input.BusinessID, &input.ToLocationID)
	if err != nil {
		return nil, err
	}
	if len(input.Items) == 0 {
		return nil, ErrInvalidTransfer
	}
	return s.repo.Transfer(TransferInput{
		BusinessID:     input.BusinessID,
		FromLocationID: from,
		ToLocationID:   to,
		Note:           input.Note,
		CreatedBy:      input.CreatedBy,
		Items:          input.Items,
	})
}
