// Package events defines the domain events that business modules publish and
// the integrations module delivers as signed webhooks.
package events

import (
	"log"

	"github.com/google/uuid"
)

// Supported webhook event types.
const (
	TypeSaleCreated      = "sale.created"
	TypePurchaseReceived = "purchase.received"
	TypePaymentRecorded  = "payment.recorded"
	TypeStockLow         = "stock.low"
)

// AllTypes lists every supported webhook event in stable order.
var AllTypes = []string{
	TypeSaleCreated,
	TypePurchaseReceived,
	TypePaymentRecorded,
	TypeStockLow,
}

// IsValidType reports whether eventType is a supported webhook event.
func IsValidType(eventType string) bool {
	for _, known := range AllTypes {
		if eventType == known {
			return true
		}
	}
	return false
}

// Event is one business change ready for asynchronous webhook delivery.
type Event struct {
	BusinessID uuid.UUID
	Type       string
	Data       any
}

// Publisher accepts domain events for delivery. Business modules publish
// best-effort after their transaction commits; a publish failure must be
// logged and must not fail the business operation.
type Publisher interface {
	Publish(Event) error
}

// First returns the first non-nil publisher from optional constructor values.
func First(publishers ...Publisher) Publisher {
	for _, publisher := range publishers {
		if publisher != nil {
			return publisher
		}
	}
	return nil
}

// PublishBestEffort delivers ev when a publisher is configured. Domain
// operations call it after their write commits; delivery failures are logged
// and never fail the business operation.
func PublishBestEffort(publisher Publisher, ev Event) {
	if publisher == nil {
		return
	}
	if err := publisher.Publish(ev); err != nil {
		log.Printf("events: publish %s failed: %v", ev.Type, err)
	}
}
