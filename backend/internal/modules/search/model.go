package search

import "github.com/google/uuid"

// EntityType identifies the kind of record returned by global search.
type EntityType string

const (
	EntityProduct  EntityType = "product"
	EntityCustomer EntityType = "customer"
	EntitySupplier EntityType = "supplier"
	EntitySale     EntityType = "sale"
	EntityPurchase EntityType = "purchase"
)

// Result is one ranked global search hit. The API intentionally keeps the
// payload small: clients use Type, ID and InvoiceID to build a destination.
type Result struct {
	Type      EntityType `json:"type"`
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Subtitle  string     `json:"subtitle,omitempty"`
	Reference string     `json:"reference,omitempty"`
	InvoiceID *uuid.UUID `json:"invoice_id,omitempty"`
}

// Candidate is a repository row before ranking. Aliases carry secondary search
// fields so the service can score a match without exposing them to clients.
type Candidate struct {
	Type      EntityType
	ID        uuid.UUID
	Title     string
	Aliases   []string
	Subtitle  string
	Reference string
	InvoiceID *uuid.UUID
}
