package purchases

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/businessos/backend/internal/shared/tax"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// reorderDefaultThreshold mirrors the stock_levels low_stock_threshold default
// and is used when a stock level row does not exist yet.
const reorderDefaultThreshold int64 = 200

// ReorderNotifier raises a notification when a draft reorder PO is created.
// Satisfied by notifications.Generator.
type ReorderNotifier interface {
	NotifyReorderDraft(businessID, purchaseID uuid.UUID, poNumber string, itemCount int, totalAmount int64) error
}

// ReorderGenerator scans stock and drafts purchase orders for products that
// fell to or below their reorder point, grouped by preferred supplier.
type ReorderGenerator struct {
	repo     Repository
	db       *gorm.DB
	notifier ReorderNotifier
}

func NewReorderGenerator(db *gorm.DB, notifier ReorderNotifier) *ReorderGenerator {
	return &ReorderGenerator{repo: NewRepository(db), db: db, notifier: notifier}
}

type reorderCandidate struct {
	BusinessID      uuid.UUID
	SupplierID      uuid.UUID
	ProductID       uuid.UUID
	ProductName     string
	Quantity        int64
	ReorderPoint    int64
	ReorderQuantity int64
	Threshold       int64
	CostPrice       int64
	TaxRateID       *uuid.UUID
	TaxName         string
	TaxRateBps      int64
}

type reorderSnapshotLine struct {
	ProductID       uuid.UUID `json:"product_id"`
	ProductName     string    `json:"product_name"`
	OrderedQuantity int64     `json:"ordered_quantity"`
	StockQuantity   int64     `json:"stock_quantity"`
	ReorderPoint    int64     `json:"reorder_point"`
	ReorderQuantity int64     `json:"reorder_quantity"`
	Threshold       int64     `json:"threshold"`
}

// Run generates at most one draft PO per supplier per business, skipping any
// supplier that already has an open draft order. It returns the number of POs
// created.
func (g *ReorderGenerator) Run() (int, error) {
	var rows []reorderCandidate
	err := g.db.Raw(`
		SELECT p.business_id,
		       p.supplier_id,
		       p.id AS product_id,
		       p.name AS product_name,
		       COALESCE(sl.quantity, 0) AS quantity,
		       COALESCE(p.reorder_point, sl.low_stock_threshold, ?) AS reorder_point,
		       COALESCE(p.reorder_quantity, sl.low_stock_threshold, ?) AS reorder_quantity,
		       COALESCE(sl.low_stock_threshold, ?) AS threshold,
		       p.cost_price,
		       p.tax_rate_id,
		       COALESCE(tr.name, dtr.name, '') AS tax_name,
		       COALESCE(tr.rate_bps, dtr.rate_bps, 0) AS tax_rate_bps
		FROM products p
		JOIN suppliers sup
		  ON sup.id = p.supplier_id
		 AND sup.business_id = p.business_id
		 AND sup.deleted_at IS NULL
		LEFT JOIN tax_rates tr
		  ON tr.id = p.tax_rate_id
		LEFT JOIN LATERAL (
		    SELECT name, rate_bps
		    FROM tax_rates
		    WHERE business_id = p.business_id
		      AND kind = 'vat'
		      AND is_default
		      AND active
		    LIMIT 1
		) dtr ON TRUE
		LEFT JOIN (
		    SELECT business_id, product_id,
		           SUM(quantity) AS quantity,
		           MIN(low_stock_threshold) AS low_stock_threshold
		    FROM stock_levels
		    GROUP BY business_id, product_id
		) sl
		  ON sl.product_id = p.id
		 AND sl.business_id = p.business_id
		WHERE p.supplier_id IS NOT NULL
		  AND COALESCE(sl.quantity, 0) <= COALESCE(p.reorder_point, sl.low_stock_threshold, ?)
		ORDER BY p.business_id, p.supplier_id, p.name
	`, reorderDefaultThreshold, reorderDefaultThreshold, reorderDefaultThreshold, reorderDefaultThreshold).Scan(&rows).Error
	if err != nil {
		return 0, err
	}

	byBusiness := make(map[uuid.UUID]map[uuid.UUID][]reorderCandidate)
	for _, row := range rows {
		if byBusiness[row.BusinessID] == nil {
			byBusiness[row.BusinessID] = make(map[uuid.UUID][]reorderCandidate)
		}
		byBusiness[row.BusinessID][row.SupplierID] = append(byBusiness[row.BusinessID][row.SupplierID], row)
	}

	created := 0
	for businessID, bySupplier := range byBusiness {
		openDrafts, err := g.repo.SuppliersWithOpenDraft(businessID)
		if err != nil {
			return created, err
		}
		for supplierID, candidates := range bySupplier {
			if openDrafts[supplierID] {
				continue
			}

			items := make([]PurchaseLineItem, 0, len(candidates))
			snapshot := make([]reorderSnapshotLine, 0, len(candidates))
			var taxTotal int64
			for _, candidate := range candidates {
				orderQty := candidate.ReorderQuantity
				if orderQty <= 0 {
					orderQty = 1
				}
				net, taxAmount, gross, calcErr := tax.Line(candidate.CostPrice, orderQty, candidate.TaxRateBps, false)
				if calcErr != nil {
					log.Printf("reorder: skipping product %s: %v", candidate.ProductID, calcErr)
					continue
				}
				taxTotal += taxAmount
				items = append(items, PurchaseLineItem{
					ProductID:   candidate.ProductID,
					Quantity:    orderQty,
					UnitCost:    candidate.CostPrice,
					NetUnitCost: candidate.CostPrice,
					Subtotal:    gross,
					TaxRateID:   candidate.TaxRateID,
					TaxName:     candidate.TaxName,
					TaxRateBps:  candidate.TaxRateBps,
					NetAmount:   net,
					TaxAmount:   taxAmount,
				})
				snapshot = append(snapshot, reorderSnapshotLine{
					ProductID:       candidate.ProductID,
					ProductName:     candidate.ProductName,
					OrderedQuantity: orderQty,
					StockQuantity:   candidate.Quantity,
					ReorderPoint:    candidate.ReorderPoint,
					ReorderQuantity: candidate.ReorderQuantity,
					Threshold:       candidate.Threshold,
				})
			}

			if len(items) == 0 {
				continue
			}
			raw, err := json.Marshal(snapshot)
			if err != nil {
				return created, err
			}

			withholdingRate, err := g.repo.DefaultWithholdingRate(businessID)
			if err != nil {
				log.Printf("reorder: skipping supplier %s: %v", supplierID, err)
				continue
			}
			var withholdingTax int64
			if withholdingRate > 0 {
				totalNet := int64(0)
				for _, item := range items {
					totalNet += item.NetAmount
				}
				if _, amount, _, calcErr := tax.Line(totalNet, 1, withholdingRate, false); calcErr == nil {
					withholdingTax = amount
				}
			}
			purchase, err := g.repo.CreateReorderDraft(businessID, supplierID, items, raw, taxTotal, withholdingRate, withholdingTax)
			if err != nil {
				// One bad supplier must not abort the whole sweep.
				log.Printf("reorder: skipping supplier %s: %v", supplierID, err)
				continue
			}
			created++

			if g.notifier != nil {
				if nerr := g.notifier.NotifyReorderDraft(businessID, purchase.ID, purchase.PONumber, len(items), purchase.TotalAmount); nerr != nil {
					log.Printf("reorder: notification failed: %v", nerr)
				}
			}
		}
	}
	return created, nil
}

// StartReorderScheduler runs a reorder sweep immediately and then every
// interval until the returned stop function is called.
func StartReorderScheduler(db *gorm.DB, notifier ReorderNotifier, interval time.Duration) func() {
	ctx, cancel := context.WithCancel(context.Background())
	g := NewReorderGenerator(db, notifier)

	run := func() {
		if n, err := g.Run(); err != nil {
			log.Printf("reorder: generation failed: %v", err)
		} else if n > 0 {
			log.Printf("reorder: generated %d draft purchase order(s)", n)
		}
	}

	go func() {
		run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				run()
			case <-ctx.Done():
				return
			}
		}
	}()
	return cancel
}
