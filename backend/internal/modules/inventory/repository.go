package inventory

import (
	"errors"
	"sort"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository interface {
	RecordMovement(movement *StockMovement, direction MovementDirection) (*StockLevel, error)
	GetStockLevel(productID, businessID, locationID uuid.UUID) (*StockLevel, error)
	ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error)
	ListLowStock(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error)
	ListMovements(productID, businessID uuid.UUID, locationID *uuid.UUID) ([]StockMovement, error)
	TotalStock(businessID uuid.UUID, locationID *uuid.UUID) (int64, error)
	RecordMovementTx(tx *gorm.DB, businessID, locationID, productID uuid.UUID, movementType string, quantity int64, note string) error
	Transfer(input TransferInput) (*StockTransfer, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

func (r *repository) RecordMovementTx(tx *gorm.DB, businessID, locationID, productID uuid.UUID, movementType string, quantity int64, note string) error {
	movement := &StockMovement{
		BusinessID: businessID,
		LocationID: locationID,
		ProductID:  productID,
		Type:       MovementType(movementType),
		Quantity:   quantity,
		Note:       note,
	}
	_, err := recordMovementCore(tx, movement, DirectionIn)
	return err
}

func (r *repository) RecordMovement(movement *StockMovement, direction MovementDirection) (*StockLevel, error) {
	var level StockLevel
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var err error
		level, err = recordMovementCore(tx, movement, direction)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &level, nil
}

func recordMovementCore(tx *gorm.DB, movement *StockMovement, direction MovementDirection) (StockLevel, error) {
	level, err := lockLevelTx(tx, movement.BusinessID, movement.LocationID, movement.ProductID)
	if err != nil {
		return StockLevel{}, err
	}
	signedQty := SignedQuantity(movement.Type, direction, movement.Quantity)
	if level.Quantity+signedQty < 0 {
		return level, ErrInsufficientStock
	}
	level.Quantity += signedQty
	if err := tx.Model(&StockLevel{}).Where("id = ?", level.ID).Update("quantity", level.Quantity).Error; err != nil {
		return level, err
	}
	movement.Quantity = signedQty
	if err := tx.Create(movement).Error; err != nil {
		return level, err
	}
	return level, nil
}

func lockLevelTx(tx *gorm.DB, businessID, locationID, productID uuid.UUID) (StockLevel, error) {
	var level StockLevel
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("business_id = ? AND location_id = ? AND product_id = ?", businessID, locationID, productID).
		First(&level).Error
	if err == nil {
		return level, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return level, err
	}
	level = StockLevel{BusinessID: businessID, LocationID: locationID, ProductID: productID}
	if err := tx.Create(&level).Error; err != nil {
		// Another request may have created the row between the read and the
		// insert. Retry the locked read so the caller updates the real row.
		if retry := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("business_id = ? AND location_id = ? AND product_id = ?", businessID, locationID, productID).
			First(&level).Error; retry == nil {
			return level, nil
		}
		return level, err
	}
	return level, nil
}

func (r *repository) GetStockLevel(productID, businessID, locationID uuid.UUID) (*StockLevel, error) {
	var level StockLevel
	if err := r.db.Where("product_id = ? AND business_id = ? AND location_id = ?", productID, businessID, locationID).First(&level).Error; err != nil {
		return nil, err
	}
	return &level, nil
}

func (r *repository) ListStockLevels(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error) {
	var levels []StockLevel
	query := r.db.Where("business_id = ?", businessID)
	if locationID != nil {
		query = query.Where("location_id = ?", *locationID)
	}
	err := query.Order("location_id asc, product_id asc").Find(&levels).Error
	return levels, err
}

func (r *repository) ListLowStock(businessID uuid.UUID, locationID *uuid.UUID) ([]StockLevel, error) {
	var levels []StockLevel
	query := r.db.Where("business_id = ? AND quantity <= low_stock_threshold", businessID)
	if locationID != nil {
		query = query.Where("location_id = ?", *locationID)
	}
	err := query.Order("location_id asc, product_id asc").Find(&levels).Error
	return levels, err
}

func (r *repository) TotalStock(businessID uuid.UUID, locationID *uuid.UUID) (int64, error) {
	var total int64
	query := r.db.Model(&StockLevel{}).Where("business_id = ?", businessID)
	if locationID != nil {
		query = query.Where("location_id = ?", *locationID)
	}
	err := query.Select("COALESCE(SUM(quantity), 0)").Scan(&total).Error
	return total, err
}

func (r *repository) ListMovements(productID, businessID uuid.UUID, locationID *uuid.UUID) ([]StockMovement, error) {
	var movements []StockMovement
	query := r.db.Where("product_id = ? AND business_id = ?", productID, businessID)
	if locationID != nil {
		query = query.Where("location_id = ?", *locationID)
	}
	err := query.Order("created_at desc").Find(&movements).Error
	return movements, err
}

func (r *repository) Transfer(input TransferInput) (*StockTransfer, error) {
	if input.FromLocationID == input.ToLocationID {
		return nil, errors.New("from and to locations must differ")
	}
	if len(input.Items) == 0 {
		return nil, errors.New("a transfer needs at least one item")
	}
	quantities := make(map[uuid.UUID]int64, len(input.Items))
	for _, item := range input.Items {
		if item.Quantity <= 0 {
			return nil, errors.New("transfer quantities must be positive")
		}
		quantities[item.ProductID] += item.Quantity
	}
	products := make([]uuid.UUID, 0, len(quantities))
	for productID := range quantities {
		products = append(products, productID)
	}
	sort.Slice(products, func(i, j int) bool { return products[i].String() < products[j].String() })

	transfer := &StockTransfer{
		BusinessID:     input.BusinessID,
		FromLocationID: input.FromLocationID,
		ToLocationID:   input.ToLocationID,
		Note:           input.Note,
		CreatedBy:      input.CreatedBy,
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(transfer).Error; err != nil {
			return err
		}
		for _, productID := range products {
			quantity := quantities[productID]
			firstLocation, secondLocation := input.FromLocationID, input.ToLocationID
			if firstLocation.String() > secondLocation.String() {
				firstLocation, secondLocation = secondLocation, firstLocation
			}
			first, err := lockLevelTx(tx, input.BusinessID, firstLocation, productID)
			if err != nil {
				return err
			}
			second, err := lockLevelTx(tx, input.BusinessID, secondLocation, productID)
			if err != nil {
				return err
			}
			sourceIsFirst := firstLocation == input.FromLocationID
			source, target := second, first
			if sourceIsFirst {
				source, target = first, second
			}
			if source.Quantity < quantity {
				return ErrInsufficientStock
			}
			if err := tx.Model(&StockLevel{}).Where("id = ?", source.ID).Update("quantity", source.Quantity-quantity).Error; err != nil {
				return err
			}
			if err := tx.Model(&StockLevel{}).Where("id = ?", target.ID).Update("quantity", target.Quantity+quantity).Error; err != nil {
				return err
			}
			out := &StockMovement{BusinessID: input.BusinessID, LocationID: input.FromLocationID, ProductID: productID, TransferID: &transfer.ID, Type: MovementTransferOut, Quantity: -quantity, Note: input.Note}
			in := &StockMovement{BusinessID: input.BusinessID, LocationID: input.ToLocationID, ProductID: productID, TransferID: &transfer.ID, Type: MovementTransferIn, Quantity: quantity, Note: input.Note}
			if err := tx.Create(out).Error; err != nil {
				return err
			}
			if err := tx.Create(in).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return transfer, nil
}
