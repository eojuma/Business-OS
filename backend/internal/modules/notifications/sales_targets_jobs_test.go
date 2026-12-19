package notifications

import (
	"testing"
	"time"

	"github.com/businessos/backend/internal/modules/locations"
	"github.com/businessos/backend/internal/modules/salestargets"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func seedTargetAlertSale(t *testing.T, db *gorm.DB, businessID, productID uuid.UUID, amount int64, at time.Time) {
	t.Helper()
	locationID, err := locations.NewRepository(db).Resolve(businessID, nil)
	if err != nil {
		t.Fatalf("resolve location: %v", err)
	}
	saleID := uuid.New()
	if err := db.Exec(`
		INSERT INTO sales (id, business_id, location_id, sale_type, total_amount, created_at)
		VALUES (?, ?, ?, 'cash', ?, ?)`,
		saleID, businessID, locationID, amount, at,
	).Error; err != nil {
		t.Fatalf("seed sale: %v", err)
	}
	if err := db.Exec(`
		INSERT INTO sale_line_items (id, sale_id, product_id, quantity, unit_price, unit_cost,
		                            subtotal, net_amount, created_at)
		VALUES (?, ?, ?, 1, ?, 500, ?, ?, ?)`,
		uuid.New(), saleID, productID, amount, amount, amount, at,
	).Error; err != nil {
		t.Fatalf("seed sale line: %v", err)
	}
}

func TestGenerateSalesTargetAlerts(t *testing.T) {
	db, businessID := setupTestDB(t)
	product := createTestProduct(db, businessID)
	service := salestargets.NewService(salestargets.NewRepository(db))
	now := time.Now().UTC()
	month := now.Format(salestargets.MonthFormat)

	target, err := service.Create(salestargets.CreateInput{
		BusinessID:   businessID,
		Month:        month,
		Scope:        salestargets.ScopeBusiness,
		TargetAmount: 10000,
	})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	seedTargetAlertSale(t, db, businessID, product.ID, 8000, now)

	gen := NewGenerator(db)
	created, err := gen.GenerateSalesTargetAlerts()
	if err != nil {
		t.Fatalf("GenerateSalesTargetAlerts: %v", err)
	}
	if created != 1 {
		t.Fatalf("created = %d, want 1 threshold alert", created)
	}

	loadAlerts := func() []Notification {
		t.Helper()
		var rows []Notification
		if err := db.Where("business_id = ? AND type = ?", businessID, TypeSalesTarget).
			Order("created_at ASC").Find(&rows).Error; err != nil {
			t.Fatalf("load alerts: %v", err)
		}
		return rows
	}
	alerts := loadAlerts()
	if len(alerts) != 1 {
		t.Fatalf("alerts = %d, want 1", len(alerts))
	}
	if alerts[0].Severity != SeverityWarning || alerts[0].EntityID == nil || *alerts[0].EntityID != target.ID {
		t.Fatalf("threshold alert = %+v", alerts[0])
	}

	if created, err := gen.GenerateSalesTargetAlerts(); err != nil || created != 0 {
		t.Fatalf("second run = %d, %v; want 0, nil", created, err)
	}
	if err := db.Model(&Notification{}).Where("id = ?", alerts[0].ID).Update("is_read", true).Error; err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if created, err := gen.GenerateSalesTargetAlerts(); err != nil || created != 0 {
		t.Fatalf("after read = %d, %v; want 0, nil", created, err)
	}

	// Changing the threshold clears milestones so the next evaluation can
	// generate a fresh alert for the new rule.
	nextThreshold := 70
	if _, err := service.Update(target.ID, businessID, salestargets.UpdateInput{
		AlertThresholdPercent: &nextThreshold,
	}); err != nil {
		t.Fatalf("update threshold: %v", err)
	}
	if created, err := gen.GenerateSalesTargetAlerts(); err != nil || created != 1 {
		t.Fatalf("after threshold update = %d, %v; want 1, nil", created, err)
	}

	seedTargetAlertSale(t, db, businessID, product.ID, 2000, now)
	if created, err := gen.GenerateSalesTargetAlerts(); err != nil || created != 1 {
		t.Fatalf("achieved run = %d, %v; want 1, nil", created, err)
	}
	if created, err := gen.GenerateSalesTargetAlerts(); err != nil || created != 0 {
		t.Fatalf("achieved duplicate run = %d, %v; want 0, nil", created, err)
	}
	alerts = loadAlerts()
	if len(alerts) != 3 {
		t.Fatalf("alerts = %d, want 3", len(alerts))
	}
	if alerts[2].Severity != SeverityCritical {
		t.Fatalf("achieved severity = %q, want critical", alerts[2].Severity)
	}
}
