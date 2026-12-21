package events

import (
	"testing"

	"github.com/google/uuid"
)

func TestIsValidType(t *testing.T) {
	for _, eventType := range AllTypes {
		if !IsValidType(eventType) {
			t.Fatalf("IsValidType(%q) = false", eventType)
		}
	}
	if IsValidType("order.created") {
		t.Fatal("unknown event types must not be valid")
	}
	if len(AllTypes) != 4 {
		t.Fatalf("AllTypes = %v, want the four documented webhook events", AllTypes)
	}
}

func TestPublisherContractUsesBusinessScopedEvent(t *testing.T) {
	event := Event{
		BusinessID: uuid.New(),
		Type:       TypeSaleCreated,
		Data:       map[string]any{"sale_id": uuid.New()},
	}
	if event.BusinessID == uuid.Nil {
		t.Fatal("event must carry a business id")
	}
	var _ Publisher = publisherFunc(func(Event) error { return nil })
	_ = event
}

type publisherFunc func(Event) error

func (f publisherFunc) Publish(event Event) error { return f(event) }
