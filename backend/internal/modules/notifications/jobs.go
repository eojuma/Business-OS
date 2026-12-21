package notifications

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/businessos/backend/internal/modules/salestargets"
	"github.com/businessos/backend/internal/shared/events"
	"github.com/businessos/backend/internal/shared/salesmetrics"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Generator scans business data and persists notifications for conditions
// that need attention. It is meant to run on a schedule, not on request.
type Generator struct {
	repo      Repository
	db        *gorm.DB
	publisher events.Publisher
}

func NewGenerator(db *gorm.DB, publishers ...events.Publisher) *Generator {
	return &Generator{repo: NewRepository(db), db: db, publisher: events.First(publishers...)}
}

func (g *Generator) publishLowStock(businessID, locationID, productID uuid.UUID, productName, locationName, severity string, quantity, threshold int64) {
	events.PublishBestEffort(g.publisher, events.Event{
		BusinessID: businessID,
		Type:       events.TypeStockLow,
		Data: map[string]any{
			"product_id":    productID,
			"product_name":  productName,
			"location_id":   locationID,
			"location_name": locationName,
			"quantity":      quantity,
			"threshold":     threshold,
			"severity":      severity,
		},
	})
}

type lowStockRow struct {
	BusinessID   uuid.UUID
	LocationID   uuid.UUID
	LocationName string
	ProductID    uuid.UUID
	ProductName  string
	Unit         string
	Quantity     int64
	Threshold    int64
	Recipient    string
}

type creditRow struct {
	BusinessID   uuid.UUID
	CustomerID   uuid.UUID
	CustomerName string
	Balance      int64
	CreditLimit  int64
	Recipient    string
}

func formatCents(cents int64) string {
	return fmt.Sprintf("KSh %.2f", float64(cents)/100)
}

// GenerateLowStock creates one unread alert per product that is at or below
// its low-stock threshold. Existing unread alerts for the same product are
// left alone so the scheduler does not spam duplicates.
func (g *Generator) GenerateLowStock() (int, error) {
	var rows []lowStockRow
	err := g.db.Raw(`
		SELECT sl.business_id,
		       sl.location_id,
		       l.name AS location_name,
		       sl.product_id,
		       p.name AS product_name,
		       p.unit,
		       sl.quantity,
		       sl.low_stock_threshold AS threshold,
		       COALESCE((SELECT u.email FROM users u
		                 WHERE u.business_id = sl.business_id AND u.role IN ('owner', 'admin')
		                 ORDER BY u.created_at ASC LIMIT 1), '') AS recipient
		FROM stock_levels sl
		JOIN products p ON p.id = sl.product_id
		JOIN locations l ON l.id = sl.location_id
		WHERE sl.quantity <= sl.low_stock_threshold
	`).Scan(&rows).Error
	if err != nil {
		return 0, err
	}

	created := 0
	for _, row := range rows {
		locationID := row.LocationID
		exists, err := g.repo.ExistsUnread(row.BusinessID, TypeLowStock, row.ProductID, &locationID)
		if err != nil {
			return created, err
		}
		if exists {
			continue
		}

		severity := SeverityWarning
		if row.Quantity <= 0 {
			severity = SeverityCritical
		}

		entityID := row.ProductID
		n := &Notification{
			BusinessID: row.BusinessID,
			Type:       TypeLowStock,
			Severity:   severity,
			Recipient:  row.Recipient,
			Title:      "Low stock: " + row.ProductName,
			Message:    fmt.Sprintf("%s at %s has %d %s remaining (threshold %d).", row.ProductName, row.LocationName, row.Quantity, row.Unit, row.Threshold),
			EntityID:   &entityID,
			EntityName: row.ProductName,
			LocationID: &locationID,
		}
		if err := g.repo.Create(n); err != nil {
			return created, err
		}
		g.publishLowStock(row.BusinessID, row.LocationID, row.ProductID, row.ProductName, row.LocationName, severity, row.Quantity, row.Threshold)
		created++
	}
	return created, nil
}

// GenerateCreditAlerts creates one unread alert per customer who has used at
// least 80% of their credit limit. Reaching the limit is critical.
func (g *Generator) GenerateCreditAlerts() (int, error) {
	var rows []creditRow
	err := g.db.Raw(`
		SELECT c.business_id,
		       c.id AS customer_id,
		       c.name AS customer_name,
		       c.balance,
		       c.credit_limit,
		       COALESCE((SELECT u.email FROM users u
		                 WHERE u.business_id = c.business_id AND u.role IN ('owner', 'admin')
		                 ORDER BY u.created_at ASC LIMIT 1), '') AS recipient
		FROM customers c
		WHERE c.credit_limit > 0 AND c.balance >= (c.credit_limit * 80 / 100)
	`).Scan(&rows).Error
	if err != nil {
		return 0, err
	}

	created := 0
	for _, row := range rows {
		exists, err := g.repo.ExistsUnread(row.BusinessID, TypeCreditLimit, row.CustomerID, nil)
		if err != nil {
			return created, err
		}
		if exists {
			continue
		}

		severity := SeverityWarning
		if row.Balance >= row.CreditLimit {
			severity = SeverityCritical
		}

		entityID := row.CustomerID
		n := &Notification{
			BusinessID: row.BusinessID,
			Type:       TypeCreditLimit,
			Severity:   severity,
			Recipient:  row.Recipient,
			Title:      "Credit limit: " + row.CustomerName,
			Message:    fmt.Sprintf("%s owes %s against a %s credit limit.", row.CustomerName, formatCents(row.Balance), formatCents(row.CreditLimit)),
			EntityID:   &entityID,
			EntityName: row.CustomerName,
		}
		if err := g.repo.Create(n); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

// NotifyProductLowStock is the real-time path. It is called right after a
// stock movement (a sale or an adjustment) so the alert appears on the
// notifications page immediately instead of waiting for the next sweep.
// When stock is replenished above the threshold, any stale unread low-stock
// alert for that product is cleared.
func (g *Generator) NotifyProductLowStock(businessID, locationID, productID uuid.UUID) error {
	var row lowStockRow
	err := g.db.Raw(`
		SELECT sl.business_id,
		       sl.location_id,
		       l.name AS location_name,
		       sl.product_id,
		       p.name AS product_name,
		       p.unit,
		       sl.quantity,
		       sl.low_stock_threshold AS threshold,
		       COALESCE((SELECT u.email FROM users u
		                 WHERE u.business_id = sl.business_id AND u.role IN ('owner', 'admin')
		                 ORDER BY u.created_at ASC LIMIT 1), '') AS recipient
		FROM stock_levels sl
		JOIN products p ON p.id = sl.product_id
		JOIN locations l ON l.id = sl.location_id
		WHERE sl.business_id = ? AND sl.location_id = ? AND sl.product_id = ?
	`, businessID, locationID, productID).Scan(&row).Error
	if err != nil {
		return err
	}
	if row.ProductID == uuid.Nil {
		return nil
	}

	if row.Quantity > row.Threshold {
		return g.repo.MarkReadByEntity(businessID, TypeLowStock, productID, &locationID)
	}

	exists, err := g.repo.ExistsUnread(businessID, TypeLowStock, productID, &locationID)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	severity := SeverityWarning
	if row.Quantity <= 0 {
		severity = SeverityCritical
	}

	entityID := row.ProductID
	err = g.repo.Create(&Notification{
		BusinessID: row.BusinessID,
		Type:       TypeLowStock,
		Severity:   severity,
		Recipient:  row.Recipient,
		Title:      "Low stock: " + row.ProductName,
		Message:    fmt.Sprintf("%s at %s has %d %s remaining (threshold %d).", row.ProductName, row.LocationName, row.Quantity, row.Unit, row.Threshold),
		EntityID:   &entityID,
		EntityName: row.ProductName,
		LocationID: &locationID,
	})
	if err != nil {
		return err
	}
	g.publishLowStock(row.BusinessID, row.LocationID, row.ProductID, row.ProductName, row.LocationName, severity, row.Quantity, row.Threshold)
	return nil
}

// NotifyReorderDraft records that an automated draft purchase order was
// created, referencing the PO so it is reachable for review.
func (g *Generator) NotifyReorderDraft(businessID, purchaseID uuid.UUID, poNumber string, itemCount int, totalAmount int64) error {
	var recipient string
	if err := g.db.Raw(`
		SELECT COALESCE((SELECT u.email FROM users u
		                 WHERE u.business_id = ? AND u.role IN ('owner', 'admin')
		                 ORDER BY u.created_at ASC LIMIT 1), '')
	`, businessID).Scan(&recipient).Error; err != nil {
		return err
	}

	entityID := purchaseID
	return g.repo.Create(&Notification{
		BusinessID: businessID,
		Type:       TypeReorderDraft,
		Severity:   SeverityWarning,
		Recipient:  recipient,
		Title:      "Reorder draft: " + poNumber,
		Message:    fmt.Sprintf("Draft purchase order %s was created for %d low-stock item(s), total %s.", poNumber, itemCount, formatCents(totalAmount)),
		EntityID:   &entityID,
		EntityName: poNumber,
	})
}

func salesTargetLabel(target salestargets.Target) string {
	switch target.Scope {
	case salestargets.ScopeProduct:
		if target.ProductName != "" {
			return target.ProductName
		}
		return "Product"
	case salestargets.ScopeCategory:
		if target.Category != "" {
			return "Category: " + target.Category
		}
		return "Category"
	default:
		return "All sales"
	}
}

// GenerateSalesTargetAlerts creates threshold and achievement alerts for
// current-month sales targets. Each milestone is recorded once per target and
// stays deduplicated even after the notification is read, so the scheduler
// does not spam the same alert until the target itself changes.
func (g *Generator) GenerateSalesTargetAlerts() (int, error) {
	month, err := salestargets.ParseMonth("")
	if err != nil {
		return 0, err
	}
	repo := salestargets.NewRepository(g.db)
	targets, err := repo.ListAllByMonth(context.Background(), month)
	if err != nil {
		return 0, err
	}
	byBusiness := make(map[uuid.UUID][]salestargets.Target)
	for _, target := range targets {
		byBusiness[target.BusinessID] = append(byBusiness[target.BusinessID], target)
	}

	created := 0
	for businessID, list := range byBusiness {
		snapshot, err := salesmetrics.Load(g.db, businessID, month, month.AddDate(0, 1, 0), nil)
		if err != nil {
			return created, err
		}
		var recipient string
		if err := g.db.Raw(`
			SELECT COALESCE((SELECT u.email FROM users u
			                 WHERE u.business_id = ? AND u.role IN ('owner', 'admin')
			                 ORDER BY u.created_at ASC LIMIT 1), '')
		`, businessID).Scan(&recipient).Error; err != nil {
			return created, err
		}

		for _, target := range list {
			actual := salestargets.ActualForTarget(target, snapshot)
			progress := salestargets.CalculateProgress(target.TargetAmount, actual, target.AlertThresholdPercent)
			label := salesTargetLabel(target)
			monthLabel := target.Month.UTC().Format("January 2006")

			type milestone struct {
				key      string
				severity string
				title    string
				message  string
				reached  bool
			}
			milestones := []milestone{
				{
					key:      salestargets.MilestoneThreshold,
					severity: SeverityWarning,
					title:    "Sales target threshold reached: " + label,
					message: fmt.Sprintf("%s reached %d%% of its %s sales target (%s of %s).",
						label, target.AlertThresholdPercent, monthLabel,
						formatCents(progress.ActualAmount), formatCents(target.TargetAmount)),
					reached: progress.ThresholdReached && target.AlertThresholdPercent < 100,
				},
				{
					key:      salestargets.MilestoneAchieved,
					severity: SeverityCritical,
					title:    "Sales target achieved: " + label,
					message: fmt.Sprintf("%s reached its %s sales target (%s of %s).",
						label, monthLabel,
						formatCents(progress.ActualAmount), formatCents(target.TargetAmount)),
					reached: progress.Achieved,
				},
			}

			for _, m := range milestones {
				if !m.reached {
					continue
				}
				claimed := false
				err := g.db.Transaction(func(tx *gorm.DB) error {
					ok, err := repo.ClaimAlertTx(tx, target.ID, m.key)
					if err != nil || !ok {
						return err
					}
					claimed = true
					entityID := target.ID
					return tx.Create(&Notification{
						BusinessID: businessID,
						Type:       TypeSalesTarget,
						Severity:   m.severity,
						Recipient:  recipient,
						Title:      m.title,
						Message:    m.message,
						EntityID:   &entityID,
						EntityName: label,
					}).Error
				})
				if err != nil {
					return created, err
				}
				if claimed {
					created++
				}
			}
		}
	}
	return created, nil
}

// Run executes every generation pass once and logs a summary.
func (g *Generator) Run() {
	if n, err := g.GenerateLowStock(); err != nil {
		log.Printf("notifications: low-stock generation failed: %v", err)
	} else if n > 0 {
		log.Printf("notifications: generated %d low-stock alert(s)", n)
	}

	if n, err := g.GenerateCreditAlerts(); err != nil {
		log.Printf("notifications: credit-limit generation failed: %v", err)
	} else if n > 0 {
		log.Printf("notifications: generated %d credit-limit alert(s)", n)
	}

	if n, err := g.GenerateSalesTargetAlerts(); err != nil {
		log.Printf("notifications: sales-target generation failed: %v", err)
	} else if n > 0 {
		log.Printf("notifications: generated %d sales-target alert(s)", n)
	}
}

// StartScheduler runs generation immediately, then on every tick for the
// lifetime of the process. Intended to be called from main as a goroutine.
// Returns a stop function to gracefully shut down the scheduler.
func StartScheduler(db *gorm.DB, interval time.Duration, publishers ...events.Publisher) func() {
	ctx, cancel := context.WithCancel(context.Background())
	g := NewGenerator(db, publishers...)
	go func() {
		g.Run()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				g.Run()
			case <-ctx.Done():
				return
			}
		}
	}()
	return cancel
}
