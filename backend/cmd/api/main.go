package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/businessos/backend/internal/config"
	"github.com/businessos/backend/internal/modules/integrations"
	"github.com/businessos/backend/internal/modules/invoices"
	"github.com/businessos/backend/internal/modules/notifications"
	"github.com/businessos/backend/internal/modules/purchases"
	"github.com/businessos/backend/internal/router"
	"github.com/businessos/backend/internal/shared/database"
	"github.com/businessos/backend/internal/shared/email"
	"github.com/businessos/backend/internal/shared/migrations"
	"github.com/google/uuid"
)

// reminderEmailSender adapts the transactional email sender to the reminder
// hook used by the dunning sweep.
type reminderEmailSender struct{ sender email.Sender }

func (a reminderEmailSender) Send(ctx context.Context, to, subject, body string) error {
	return a.sender.Send(ctx, email.Message{To: to, Subject: subject, Text: body})
}

// reminderNotifier writes an in-app notification when a reminder is sent.
type reminderNotifier struct{ repo notifications.Repository }

func (a reminderNotifier) Notify(_ context.Context, businessID, customerID, invoiceID uuid.UUID, invoiceNumber string, daysOverdue int) error {
	_ = invoiceID
	entity := customerID
	return a.repo.Create(&notifications.Notification{
		BusinessID: businessID,
		Type:       notifications.TypeCreditReminder,
		Severity:   notifications.SeverityWarning,
		Title:      "Payment reminder sent",
		Message:    fmt.Sprintf("Reminder sent for invoice %s (%d day(s) overdue).", invoiceNumber, daysOverdue),
		EntityID:   &entity,
		EntityName: invoiceNumber,
	})
}

// main is the entry point for the business-os API server.
// It loads configuration, connects to the database, runs migrations,
// starts background schedulers, and launches the HTTP router.
func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	db := database.NewPostgres(cfg)
	_ = database.NewRedis(cfg)

	if len(os.Args) >= 3 && os.Args[1] == "migrate" {
		switch os.Args[2] {
		case "up":
			if err := migrations.Up(db); err != nil {
				log.Fatalf("failed to run migrations: %v", err)
			}
		case "down":
			if err := migrations.Down(db); err != nil {
				log.Fatalf("failed to roll back migration: %v", err)
			}
		default:
			log.Fatalf("unknown migration command %q (expected up or down)", os.Args[2]) //nolint:gosec
		}
		return
	}

	if err := migrations.Up(db); err != nil {
		log.Fatalf("failed to run migrations: %v", err)
	}

	integrationPublisher := integrations.NewPublisher(db)

	// Background alerts: low stock and credit limits. Runs once at startup
	// and then every 15 minutes.
	notifications.StartScheduler(db, 15*time.Minute, integrationPublisher)

	// Automated reorder: drafts purchase orders for items at/below their
	// reorder point, grouped by preferred supplier, and alerts via the
	// notifications generator above.
	notifGenerator := notifications.NewGenerator(db, integrationPublisher)
	purchases.StartReorderScheduler(db, notifGenerator, 15*time.Minute)

	// Outbound webhooks: claim due deliveries and POST signed payloads with
	// retries. Stops before the HTTP server drains on shutdown.
	stopDispatcher := integrations.StartDispatcher(db, cfg)

	// Credit dunning: email overdue customers on the configured cadence.
	mailer := email.NewFromConfig(cfg)
	invoices.StartReminderScheduler(db, reminderEmailSender{sender: mailer}, reminderNotifier{repo: notifications.NewRepository(db)}, cfg.CreditReminderDays, cfg.CreditReminderInterval)

	engine, waitAuthBackground := router.New(db, cfg)

	server := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("business-os api starting on :%s (env=%s)", cfg.AppPort, cfg.AppEnv)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	stopDispatcher()
	log.Printf("business-os api shutting down")

	// Drain HTTP handlers first so no request can enqueue more background work,
	// then wait for pending verification sends. Each phase gets its own bounded
	// window so draining cannot starve the background wait.
	httpCtx, cancelHTTP := context.WithTimeout(context.Background(), 30*time.Second)
	if err := server.Shutdown(httpCtx); err != nil {
		log.Printf("server shutdown: %v", err)
		// Force remaining connections closed so no handler can enqueue work
		// after the background wait begins.
		if closeErr := server.Close(); closeErr != nil {
			log.Printf("server close: %v", closeErr)
		}
	}
	cancelHTTP()

	bgCtx, cancelBG := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelBG()
	waitAuthBackground(bgCtx)
	log.Printf("business-os api stopped")
}
