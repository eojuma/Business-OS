package locations

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrInvalidLocation      = errors.New("location name is required")
	ErrLastLocation         = errors.New("at least one active location is required")
	ErrDefaultLocation      = errors.New("the default location cannot be deactivated")
	ErrLocationCodeConflict = errors.New("location code already exists")
)

type CreateInput struct {
	BusinessID uuid.UUID
	Name       string
	Code       string
	Address    string
	IsDefault  bool
}
type UpdateInput struct {
	Name      *string
	Code      *string
	Address   *string
	Active    *bool
	IsDefault *bool
}

type Service interface {
	Create(input CreateInput) (*Location, error)
	List(businessID uuid.UUID, includeInactive bool) ([]Location, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*Location, error)
	Delete(id, businessID uuid.UUID) error
	Default(businessID uuid.UUID) (*Location, error)
}

type service struct{ repo Repository }

func NewService(repo Repository) Service { return &service{repo: repo} }

func clean(name, code, address string) (string, string, string) {
	return strings.TrimSpace(name), strings.TrimSpace(code), strings.TrimSpace(address)
}

func (s *service) Create(input CreateInput) (*Location, error) {
	name, code, address := clean(input.Name, input.Code, input.Address)
	if name == "" {
		return nil, ErrInvalidLocation
	}
	location := &Location{BusinessID: input.BusinessID, Name: name, Code: code, Address: address, Active: true, IsDefault: input.IsDefault}
	if err := s.repo.Create(location); err != nil {
		if isDuplicate(err) {
			return nil, ErrLocationCodeConflict
		}
		return nil, err
	}
	return location, nil
}

func (s *service) List(businessID uuid.UUID, includeInactive bool) ([]Location, error) {
	return s.repo.List(businessID, includeInactive)
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*Location, error) {
	location, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, err
	}
	if input.Name != nil {
		location.Name = strings.TrimSpace(*input.Name)
	}
	if input.Code != nil {
		location.Code = strings.TrimSpace(*input.Code)
	}
	if input.Address != nil {
		location.Address = strings.TrimSpace(*input.Address)
	}
	if location.Name == "" {
		return nil, ErrInvalidLocation
	}
	if input.Active != nil {
		if !*input.Active && location.IsDefault {
			return nil, ErrDefaultLocation
		}
		if !*input.Active {
			all, err := s.repo.List(businessID, false)
			if err != nil {
				return nil, err
			}
			active := 0
			for _, candidate := range all {
				if candidate.Active && candidate.ID != location.ID {
					active++
				}
			}
			if active == 0 {
				return nil, ErrLastLocation
			}
		}
		location.Active = *input.Active
	}
	if input.IsDefault != nil {
		if *input.IsDefault && !location.Active {
			return nil, ErrDefaultLocation
		}
		location.IsDefault = *input.IsDefault
	}
	if err := s.repo.Update(location); err != nil {
		if isDuplicate(err) {
			return nil, ErrLocationCodeConflict
		}
		return nil, err
	}
	return location, nil
}

func (s *service) Delete(id, businessID uuid.UUID) error {
	location, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return err
	}
	if location.IsDefault {
		return ErrDefaultLocation
	}
	all, err := s.repo.List(businessID, false)
	if err != nil {
		return err
	}
	active := 0
	for _, candidate := range all {
		if candidate.Active && candidate.ID != location.ID {
			active++
		}
	}
	if active == 0 {
		return ErrLastLocation
	}
	return s.repo.Deactivate(id, businessID)
}

func (s *service) Default(businessID uuid.UUID) (*Location, error) {
	return s.repo.FindDefault(businessID)
}

func isDuplicate(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	return strings.Contains(message, "23505") || strings.Contains(message, "ux_locations")
}
