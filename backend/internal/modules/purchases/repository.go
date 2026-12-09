package purchases

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/modules/products"
	"github.com/businessos/backend/internal/modules/suppliers"
	"github.com/businessos/backend/internal/shared/tax"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// lockForUpdate is the row-lock mode used when mutating a purchase.
const lockForUpdate = "UPDATE"

type InventoryReceiver interface {
	RecordMovementTx(tx *gorm.DB, businessID, locationID, productID uuid.UUID, movementType string, quantity int64, note string) error
}
type SupplierCharger interface {
	AddOutstandingTx(tx *gorm.DB, id, businessID uuid.UUID, amount int64) error
	SetPaymentDueDateTx(tx *gorm.DB, id, businessID uuid.UUID, receivedAt time.Time) (*time.Time, error)
}
type ProductCostUpdater interface {
	UpdateCostPriceTx(tx *gorm.DB, businessID, productID uuid.UUID, costPrice int64) error
}

type Repository interface {
	Create(purchase *Purchase, items []PurchaseLineItem) error
	FindByID(id, businessID uuid.UUID) (*Purchase, error)
	List(businessID uuid.UUID, supplierID *uuid.UUID) ([]Purchase, error)
	Receive(id, businessID uuid.UUID, items []ReceiveItemInput, inventory InventoryReceiver, suppliers SupplierCharger, products ProductCostUpdater) (*Purchase, error)
	ListPaginated(businessID uuid.UUID, page, limit int, status *string, supplierID *uuid.UUID, locationID *uuid.UUID, dateFrom *string, dateTo *string, poNumber *string) ([]Purchase, int64, error)
	Update(id, businessID uuid.UUID, supplierID uuid.UUID, locationID *uuid.UUID, amountPaid int64, note string, expectedAt *time.Time, taxInclusive bool, taxAmount, withholdingRateBps, withholdingTaxAmount int64, items []PurchaseLineItem) (*Purchase, error)
	Delete(id, businessID uuid.UUID) error
	CreateReorderDraft(businessID, supplierID uuid.UUID, items []PurchaseLineItem, snapshot json.RawMessage, taxAmount, withholdingRateBps, withholdingTaxAmount int64) (*Purchase, error)
	SuppliersWithOpenDraft(businessID uuid.UUID) (map[uuid.UUID]bool, error)
	GetProductPricing(businessID, productID uuid.UUID) (products.Pricing, error)
	DefaultWithholdingRate(businessID uuid.UUID) (int64, error)
}

type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

// validateProductsTx ensures every referenced product belongs to the purchase's
// business. Product IDs come straight from the request, so without this check a
// caller could attach another business's product to a purchase.
func validateProductsTx(tx *gorm.DB, businessID uuid.UUID, items []PurchaseLineItem) error {
	ids := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]bool, len(items))
	for _, item := range items {
		if seen[item.ProductID] {
			continue
		}
		seen[item.ProductID] = true
		ids = append(ids, item.ProductID)
	}
	var count int64
	if err := tx.Model(&products.Product{}).
		Where("business_id = ? AND id IN ?", businessID, ids).
		Count(&count).Error; err != nil {
		return err
	}
	if int(count) != len(ids) {
		return products.ErrProductNotFound
	}
	return nil
}

// GetProductPricing returns the tax-aware catalogue view used while building
// purchase lines.
func (r *repository) GetProductPricing(businessID, productID uuid.UUID) (products.Pricing, error) {
	return products.NewRepository(r.db).GetPricing(businessID, productID)
}

// DefaultWithholdingRate returns the active default withholding rate, or zero
// when the business has not configured one.
func (r *repository) DefaultWithholdingRate(businessID uuid.UUID) (int64, error) {
	var rateBps int64
	err := r.db.Table("tax_rates").
		Select("rate_bps").
		Where("business_id = ? AND kind = ? AND is_default AND active", businessID, "withholding").
		Scan(&rateBps).Error
	return rateBps, err
}

func (r *repository) Create(purchase *Purchase, items []PurchaseLineItem) error {
	// Reserve the PO number in the same transaction as the insert so a failed
	// create does not consume a sequence.
	return r.db.Transaction(func(tx *gorm.DB) error {
		return insertPurchaseTx(tx, purchase, items)
	})
}

// insertPurchaseTx assigns a PO number and creates the purchase and its lines
// inside the caller's transaction.
func insertPurchaseTx(tx *gorm.DB, purchase *Purchase, items []PurchaseLineItem) error {
	locationID, err := locations.ResolveTx(tx, purchase.BusinessID, &purchase.LocationID)
	if err != nil {
		return err
	}
	purchase.LocationID = locationID
	// Lock the supplier row for the duration of the insert so purchase
	// creation serializes with supplier archiving. Soft deletion keeps the
	// row, so the foreign key alone would admit purchases that reference
	// an archived supplier.
	var supplier suppliers.Supplier
	err = tx.Clauses(clause.Locking{Strength: lockForUpdate}).
		Where("id = ? AND business_id = ? AND deleted_at IS NULL", purchase.SupplierID, purchase.BusinessID).
		First(&supplier).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return suppliers.ErrSupplierNotFound
	}
	if err != nil {
		return err
	}
	if err := validateProductsTx(tx, purchase.BusinessID, items); err != nil {
		return err
	}

	poNumber, err := nextPONumberTx(tx, purchase.BusinessID, time.Now().Year())
	if err != nil {
		return err
	}
	purchase.PONumber = poNumber
	if err := tx.Create(purchase).Error; err != nil {
		return err
	}
	for i := range items {
		items[i].PurchaseID = purchase.ID
	}
	if err := tx.Create(&items).Error; err != nil {
		return err
	}
	purchase.Items = items
	return nil
}

// CreateReorderDraft creates an automated draft purchase for a supplier and
// records the stock snapshot that triggered it.
func (r *repository) CreateReorderDraft(businessID, supplierID uuid.UUID, items []PurchaseLineItem, snapshot json.RawMessage, taxAmount, withholdingRateBps, withholdingTaxAmount int64) (*Purchase, error) {
	var total int64
	for i := range items {
		if items[i].Subtotal == 0 {
			items[i].Subtotal = items[i].Quantity * items[i].UnitCost
		}
		total += items[i].Subtotal
	}
	purchase := &Purchase{
		BusinessID:           businessID,
		SupplierID:           supplierID,
		Status:               "draft",
		Source:               "reorder",
		TotalAmount:          total,
		TaxAmount:            taxAmount,
		WithholdingRateBps:   withholdingRateBps,
		WithholdingTaxAmount: withholdingTaxAmount,
		ReorderSnapshot:      snapshot,
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		return insertPurchaseTx(tx, purchase, items)
	})
	if err != nil {
		return nil, err
	}
	return purchase, nil
}

// SuppliersWithOpenDraft returns the suppliers that already have a draft
// purchase, so automated reordering can skip them.
func (r *repository) SuppliersWithOpenDraft(businessID uuid.UUID) (map[uuid.UUID]bool, error) {
	var ids []uuid.UUID
	if err := r.db.Model(&Purchase{}).
		Where("business_id = ? AND status = ?", businessID, "draft").
		Pluck("supplier_id", &ids).Error; err != nil {
		return nil, err
	}
	open := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		open[id] = true
	}
	return open, nil
}

// formatPONumber renders PO-{year}-{sequence padded to at least four digits}.
func formatPONumber(year int, sequence int64) string {
	return fmt.Sprintf("PO-%d-%04d", year, sequence)
}

// nextPONumberTx atomically reserves the next sequence for a business and year.
// The upsert locks the counter row, so concurrent creates cannot share a number;
// rollbacks also roll back the reservation.
func nextPONumberTx(tx *gorm.DB, businessID uuid.UUID, year int) (string, error) {
	var sequence int64
	row := tx.Raw(`
		INSERT INTO purchase_number_counters (business_id, year, last_sequence)
		VALUES (?, ?, 1)
		ON CONFLICT (business_id, year)
		DO UPDATE SET last_sequence = purchase_number_counters.last_sequence + 1
		RETURNING last_sequence`, businessID, year).Row()
	if err := row.Scan(&sequence); err != nil {
		return "", err
	}
	return formatPONumber(year, sequence), nil
}

func (r *repository) FindByID(id, businessID uuid.UUID) (*Purchase, error) {
	var purchase Purchase
	err := r.db.Preload("Items").Where("id = ? AND business_id = ?", id, businessID).First(&purchase).Error
	return &purchase, err
}

func (r *repository) List(businessID uuid.UUID, supplierID *uuid.UUID) ([]Purchase, error) {
	var purchases []Purchase
	query := r.db.Preload("Items").Where("business_id = ?", businessID)
	if supplierID != nil {
		query = query.Where("supplier_id = ?", *supplierID)
	}
	err := query.Order("created_at desc").Find(&purchases).Error
	return purchases, err
}

func (r *repository) ListPaginated(businessID uuid.UUID, page, limit int, status *string, supplierID *uuid.UUID, locationID *uuid.UUID, dateFrom *string, dateTo *string, poNumber *string) ([]Purchase, int64, error) {
	var purchases []Purchase
	// Model is set explicitly so Count can infer the table; empty string filters
	// are treated as absent because the HTTP layer always passes their pointers.
	query := r.db.Model(&Purchase{}).Preload("Items").Where("business_id = ?", businessID)
	if supplierID != nil {
		query = query.Where("supplier_id = ?", *supplierID)
	}
	if locationID != nil {
		query = query.Where("location_id = ?", *locationID)
	}
	if status != nil && *status != "" {
		query = query.Where("status = ?", *status)
	}
	if dateFrom != nil && *dateFrom != "" {
		query = query.Where("created_at >= ?", *dateFrom)
	}
	if dateTo != nil && *dateTo != "" {
		query = query.Where("created_at <= ?", *dateTo)
	}
	if poNumber != nil && *poNumber != "" {
		query = query.Where("po_number = ?", *poNumber)
	}
	var total int64
	query.Count(&total)
	query = query.Offset((page - 1) * limit).Limit(limit).Order("created_at desc")
	err := query.Find(&purchases).Error
	if err != nil {
		return nil, 0, err
	}
	return purchases, total, nil
}

type receiveQuantities struct {
	Received    int64
	Discrepancy int64
}

func (q *receiveQuantities) add(received, discrepancy int64) {
	q.Received += received
	q.Discrepancy += discrepancy
}

// receivePlan resolves a receive request into the good and rejected quantity
// for each line item index. An empty request means "receive every remaining
// quantity"; rejected units are only recorded when explicitly requested.
func receivePlan(items []PurchaseLineItem, requested []ReceiveItemInput) (map[int]receiveQuantities, error) {
	plan := make(map[int]receiveQuantities)
	if len(requested) == 0 {
		for idx := range items {
			if remaining := items[idx].RemainingQty(); remaining > 0 {
				plan[idx] = receiveQuantities{Received: remaining}
			}
		}
		if len(plan) == 0 {
			return nil, ErrNothingToReceive
		}
		return plan, nil
	}

	indexesByProduct := make(map[uuid.UUID][]int, len(items))
	indexesByItem := make(map[uuid.UUID]int, len(items))
	for idx := range items {
		productID := items[idx].ProductID
		indexesByProduct[productID] = append(indexesByProduct[productID], idx)
		if items[idx].ID != uuid.Nil {
			indexesByItem[items[idx].ID] = idx
		}
	}

	// available is the quantity still unplanned on a line. Both request shapes
	// (item_id and product_id) draw from the same plan, so mixing them cannot
	// over-allocate a line.
	available := func(idx int) int64 {
		remaining := items[idx].RemainingQty() - plan[idx].Received - plan[idx].Discrepancy
		if remaining < 0 {
			return 0
		}
		return remaining
	}

	seenItems := make(map[uuid.UUID]bool, len(requested))
	seenProducts := make(map[uuid.UUID]bool, len(requested))
	for _, request := range requested {
		if request.ReceivedQty < 0 || request.DiscrepancyQty < 0 {
			return nil, ErrInvalidReceiveQuantity
		}
		if request.ReceivedQty > math.MaxInt64-request.DiscrepancyQty {
			return nil, ErrInvalidReceiveQuantity
		}
		total := request.ReceivedQty + request.DiscrepancyQty
		if total == 0 {
			return nil, ErrInvalidReceiveQuantity
		}

		// Prefer the line identity: it keeps duplicate-product lines with
		// different costs from consuming each other's quantities.
		if request.ItemID != nil {
			if seenItems[*request.ItemID] {
				return nil, ErrDuplicateReceiveItem
			}
			seenItems[*request.ItemID] = true

			idx, ok := indexesByItem[*request.ItemID]
			if !ok {
				return nil, ErrUnknownReceiveItem
			}
			if total > available(idx) {
				return nil, ErrInvalidReceiveQuantity
			}
			planned := plan[idx]
			planned.add(request.ReceivedQty, request.DiscrepancyQty)
			plan[idx] = planned
			continue
		}

		if request.ProductID == uuid.Nil {
			return nil, ErrUnknownReceiveItem
		}
		if seenProducts[request.ProductID] {
			return nil, ErrDuplicateReceiveItem
		}
		seenProducts[request.ProductID] = true

		indexes, ok := indexesByProduct[request.ProductID]
		if !ok {
			return nil, ErrUnknownReceiveItem
		}
		// Distribute across duplicate-product lines in line order so a receipt
		// can consume the remaining quantity on every matching line.
		remainingReceived := request.ReceivedQty
		remainingDiscrepancy := request.DiscrepancyQty
		for _, idx := range indexes {
			if remainingReceived == 0 && remainingDiscrepancy == 0 {
				break
			}
			lineAvailable := available(idx)
			if lineAvailable <= 0 {
				continue
			}
			takeReceived := min(remainingReceived, lineAvailable)
			lineAvailable -= takeReceived
			takeDiscrepancy := min(remainingDiscrepancy, lineAvailable)
			remainingReceived -= takeReceived
			remainingDiscrepancy -= takeDiscrepancy
			planned := plan[idx]
			planned.add(takeReceived, takeDiscrepancy)
			plan[idx] = planned
		}
		if remainingReceived > 0 || remainingDiscrepancy > 0 {
			return nil, ErrInvalidReceiveQuantity
		}
	}
	return plan, nil
}

func (r *repository) Receive(id, businessID uuid.UUID, items []ReceiveItemInput, inventory InventoryReceiver, suppliers SupplierCharger, products ProductCostUpdater) (*Purchase, error) {
	var purchase Purchase
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: lockForUpdate}).Preload("Items").Where("id = ? AND business_id = ?", id, businessID).First(&purchase).Error; err != nil {
			return err
		}
		if purchase.Status == "received" {
			return ErrAlreadyReceived
		}

		plan, err := receivePlan(purchase.Items, items)
		if err != nil {
			return err
		}

		var previouslyReceivedValue int64
		for _, item := range purchase.Items {
			value, err := tax.Prorate(item.Subtotal, item.ReceivedQty, item.Quantity)
			if err != nil {
				return err
			}
			previouslyReceivedValue += value
		}

		var newlyReceivedValue int64
		for idx, quantities := range plan {
			item := &purchase.Items[idx]
			previousValue, err := tax.Prorate(item.Subtotal, item.ReceivedQty, item.Quantity)
			if err != nil {
				return err
			}
			nextValue, err := tax.Prorate(item.Subtotal, item.ReceivedQty+quantities.Received, item.Quantity)
			if err != nil {
				return err
			}
			item.ReceivedQty += quantities.Received
			item.DiscrepancyQty += quantities.Discrepancy
			newlyReceivedValue += nextValue - previousValue
			if quantities.Received > 0 {
				if err := inventory.RecordMovementTx(tx, businessID, purchase.LocationID, item.ProductID, "restock", quantities.Received, "purchase "+purchase.ID.String()); err != nil {
					return err
				}
				netUnitCost := item.NetUnitCost
				if netUnitCost == 0 {
					netUnitCost = item.UnitCost
				}
				if err := products.UpdateCostPriceTx(tx, businessID, item.ProductID, netUnitCost); err != nil {
					return err
				}
			}
			if err := tx.Model(&PurchaseLineItem{}).Where("id = ?", item.ID).
				Updates(map[string]interface{}{
					"received_qty":    item.ReceivedQty,
					"discrepancy_qty": item.DiscrepancyQty,
				}).Error; err != nil {
				return err
			}
		}

		// Charge the supplier only for the value newly delivered, applying any
		// amount already paid to the earliest receipts so partial receipts never
		// overcharge the outstanding balance.
		totalReceivedValue := previouslyReceivedValue + newlyReceivedValue
		charge := max(int64(0), totalReceivedValue-purchase.AmountPaid) -
			max(int64(0), previouslyReceivedValue-purchase.AmountPaid)
		if charge > 0 {
			if err := suppliers.AddOutstandingTx(tx, purchase.SupplierID, businessID, charge); err != nil {
				return err
			}
		}

		now := time.Now()
		if purchase.FullyReceived() {
			purchase.Status = "received"
			purchase.ReceivedAt = &now
		}
		dueDate, err := suppliers.SetPaymentDueDateTx(tx, purchase.SupplierID, businessID, now)
		if err != nil {
			return err
		}
		purchase.DueDate = dueDate
		return tx.Model(&Purchase{}).Where("id = ? AND business_id = ?", id, businessID).Updates(map[string]interface{}{
			"status":      purchase.Status,
			"received_at": purchase.ReceivedAt,
			"due_date":    purchase.DueDate,
		}).Error
	})
	return &purchase, err
}

// Update replaces the editable fields of a draft purchase. It refuses to touch
// a purchase that has already been received, or one where any line item has
// stock against it, because changing quantities then would corrupt receipts.
func (r *repository) Update(id, businessID uuid.UUID, supplierID uuid.UUID, locationID *uuid.UUID, amountPaid int64, note string, expectedAt *time.Time, taxInclusive bool, taxAmount, withholdingRateBps, withholdingTaxAmount int64, items []PurchaseLineItem) (*Purchase, error) {
	var purchase Purchase
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: lockForUpdate}).Preload("Items").
			Where("id = ? AND business_id = ?", id, businessID).First(&purchase).Error; err != nil {
			return err
		}
		if purchase.Status == "received" {
			return ErrAlreadyReceived
		}
		for _, item := range purchase.Items {
			if item.ReceivedQty > 0 || item.DiscrepancyQty > 0 {
				return ErrPurchasePartiallyReceived
			}
		}

		resolvedLocation, err := locations.ResolveTx(tx, businessID, locationID)
		if err != nil {
			return err
		}
		// Like create, only an active supplier belonging to this business may be
		// referenced; the row is locked so it cannot be archived concurrently.
		var supplier suppliers.Supplier
		err = tx.Clauses(clause.Locking{Strength: lockForUpdate}).
			Where("id = ? AND business_id = ? AND deleted_at IS NULL", supplierID, businessID).
			First(&supplier).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return suppliers.ErrSupplierNotFound
		}
		if err != nil {
			return err
		}
		if err := validateProductsTx(tx, businessID, items); err != nil {
			return err
		}

		if err := tx.Where("purchase_id = ?", purchase.ID).Delete(&PurchaseLineItem{}).Error; err != nil {
			return err
		}

		var total int64
		for i := range items {
			items[i].PurchaseID = purchase.ID
			items[i].ReceivedQty = 0
			items[i].DiscrepancyQty = 0
			total += items[i].Subtotal
		}
		if amountPaid < 0 || amountPaid > total {
			return ErrInvalidAmountPaid
		}
		if err := tx.Create(&items).Error; err != nil {
			return err
		}
		if err := tx.Model(&Purchase{}).Where("id = ? AND business_id = ?", purchase.ID, businessID).
			Updates(map[string]interface{}{
				"supplier_id":            supplierID,
				"location_id":            resolvedLocation,
				"amount_paid":            amountPaid,
				"note":                   note,
				"expected_at":            expectedAt,
				"total_amount":           total,
				"tax_inclusive":          taxInclusive,
				"tax_amount":             taxAmount,
				"withholding_rate_bps":   withholdingRateBps,
				"withholding_tax_amount": withholdingTaxAmount,
			}).Error; err != nil {
			return err
		}
		return tx.Preload("Items").Where("id = ? AND business_id = ?", id, businessID).First(&purchase).Error
	})
	return &purchase, err
}

// Delete removes a draft purchase and its line items. It refuses to delete a
// received purchase or one with any received quantity recorded.
func (r *repository) Delete(id, businessID uuid.UUID) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var purchase Purchase
		if err := tx.Clauses(clause.Locking{Strength: lockForUpdate}).Preload("Items").
			Where("id = ? AND business_id = ?", id, businessID).First(&purchase).Error; err != nil {
			return err
		}
		if purchase.Status == "received" {
			return ErrAlreadyReceived
		}
		for _, item := range purchase.Items {
			if item.ReceivedQty > 0 || item.DiscrepancyQty > 0 {
				return ErrPurchasePartiallyReceived
			}
		}
		if err := tx.Where("purchase_id = ?", purchase.ID).Delete(&PurchaseLineItem{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND business_id = ?", id, businessID).Delete(&Purchase{}).Error
	})
}
