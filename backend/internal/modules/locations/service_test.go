package locations

import (
	"testing"

	"github.com/google/uuid"
)

type testRepository struct {
	locations map[uuid.UUID]*Location
}

func newTestRepository() *testRepository {
	return &testRepository{locations: make(map[uuid.UUID]*Location)}
}

func (r *testRepository) Create(location *Location) error {
	if location.ID == uuid.Nil {
		location.ID = uuid.New()
	}
	if location.IsDefault {
		for _, existing := range r.locations {
			if existing.BusinessID == location.BusinessID {
				existing.IsDefault = false
			}
		}
	}
	r.locations[location.ID] = location
	return nil
}
func (r *testRepository) FindByID(id, businessID uuid.UUID) (*Location, error) {
	location, ok := r.locations[id]
	if !ok || location.BusinessID != businessID {
		return nil, ErrLocationNotFound
	}
	return location, nil
}
func (r *testRepository) List(businessID uuid.UUID, includeInactive bool) ([]Location, error) {
	var out []Location
	for _, location := range r.locations {
		if location.BusinessID == businessID && (includeInactive || location.Active) {
			out = append(out, *location)
		}
	}
	return out, nil
}
func (r *testRepository) Update(location *Location) error {
	if location.IsDefault {
		for _, existing := range r.locations {
			if existing.BusinessID == location.BusinessID && existing.ID != location.ID {
				existing.IsDefault = false
			}
		}
	}
	r.locations[location.ID] = location
	return nil
}
func (r *testRepository) Deactivate(id, businessID uuid.UUID) error {
	location, ok := r.locations[id]
	if !ok || location.BusinessID != businessID {
		return ErrLocationNotFound
	}
	location.Active = false
	location.IsDefault = false
	return nil
}
func (r *testRepository) FindDefault(businessID uuid.UUID) (*Location, error) {
	for _, location := range r.locations {
		if location.BusinessID == businessID && location.IsDefault && location.Active {
			return location, nil
		}
	}
	return nil, ErrLocationNotFound
}
func (r *testRepository) Resolve(businessID uuid.UUID, requested *uuid.UUID) (uuid.UUID, error) {
	if requested != nil {
		location, ok := r.locations[*requested]
		if !ok || location.BusinessID != businessID {
			return uuid.Nil, ErrLocationNotFound
		}
		return location.ID, nil
	}
	location, err := r.FindDefault(businessID)
	if err != nil {
		return uuid.Nil, err
	}
	return location.ID, nil
}

func TestCreateAndDefaultLocation(t *testing.T) {
	repo := newTestRepository()
	service := NewService(repo)
	businessID := uuid.New()
	first, err := service.Create(CreateInput{BusinessID: businessID, Name: "Main", IsDefault: true})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := service.Create(CreateInput{BusinessID: businessID, Name: "Store B"})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if !first.IsDefault || second.IsDefault {
		t.Fatalf("defaults = %v/%v", first.IsDefault, second.IsDefault)
	}
	updated, err := service.Update(second.ID, businessID, UpdateInput{IsDefault: boolPtr(true)})
	if err != nil {
		t.Fatalf("set default: %v", err)
	}
	if !updated.IsDefault || first.IsDefault {
		t.Fatal("default did not move")
	}
}

func TestDefaultAndLastLocationGuards(t *testing.T) {
	repo := newTestRepository()
	service := NewService(repo)
	businessID := uuid.New()
	location, _ := service.Create(CreateInput{BusinessID: businessID, Name: "Main", IsDefault: true})
	if err := service.Delete(location.ID, businessID); err != ErrDefaultLocation {
		t.Fatalf("delete default = %v, want %v", err, ErrDefaultLocation)
	}
	if _, err := service.Update(location.ID, businessID, UpdateInput{Active: boolPtr(false)}); err != ErrDefaultLocation {
		t.Fatalf("deactivate default = %v, want %v", err, ErrDefaultLocation)
	}
}

func boolPtr(v bool) *bool { return &v }
