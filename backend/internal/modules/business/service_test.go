package business

import (
	"testing"

	"github.com/google/uuid"
)

type testRepository struct{ business *Business }

func (r *testRepository) Create(b *Business) error { r.business = b; return nil }
func (r *testRepository) FindByID(id uuid.UUID) (*Business, error) {
	if r.business == nil || r.business.ID != id {
		return nil, ErrBusinessNotFound
	}
	return r.business, nil
}
func (r *testRepository) Update(b *Business) error       { r.business = b; return nil }
func (r *testRepository) Exists(uuid.UUID) (bool, error) { return true, nil }

func TestUpdateSetsAndClearsLogoURL(t *testing.T) {
	id := uuid.New()
	repo := &testRepository{business: &Business{ID: id, Name: "Store"}}
	svc := NewService(repo)
	logo := " https://example.com/logo.png "
	updated, err := svc.Update(id, UpdateInput{LogoURL: &logo})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.LogoURL != "https://example.com/logo.png" {
		t.Fatalf("logo = %q", updated.LogoURL)
	}
	empty := ""
	updated, err = svc.Update(id, UpdateInput{LogoURL: &empty})
	if err != nil {
		t.Fatalf("clear logo: %v", err)
	}
	if updated.LogoURL != "" {
		t.Fatalf("logo = %q, want empty", updated.LogoURL)
	}
}
