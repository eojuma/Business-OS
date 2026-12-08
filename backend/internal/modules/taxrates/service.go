package taxrates

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrInvalidTaxRate     = errors.New("tax rate must be between 0 and 10000 basis points")
	ErrInvalidTaxRateName = errors.New("tax rate name is required")
	ErrInvalidTaxRateKind = errors.New("tax rate kind must be vat or withholding")
)

type CreateInput struct {
	BusinessID uuid.UUID
	Name       string
	Kind       Kind
	RateBps    int64
	IsDefault  bool
}

type UpdateInput struct {
	Name      *string
	RateBps   *int64
	IsDefault *bool
	Active    *bool
}

type Service interface {
	Create(input CreateInput) (*TaxRate, error)
	List(businessID uuid.UUID) ([]TaxRate, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*TaxRate, error)
	Delete(id, businessID uuid.UUID) error
}

type service struct{ repo Repository }

func NewService(repo Repository) Service { return &service{repo: repo} }

func validate(name string, kind Kind, rateBps int64) error {
	if strings.TrimSpace(name) == "" {
		return ErrInvalidTaxRateName
	}
	if !kind.Valid() {
		return ErrInvalidTaxRateKind
	}
	if rateBps < 0 || rateBps > 10000 {
		return ErrInvalidTaxRate
	}
	return nil
}

func (s *service) Create(input CreateInput) (*TaxRate, error) {
	name := strings.TrimSpace(input.Name)
	kind := input.Kind
	if kind == "" {
		kind = KindVAT
	}
	if err := validate(name, kind, input.RateBps); err != nil {
		return nil, err
	}
	rate := &TaxRate{
		BusinessID: input.BusinessID,
		Name:       name,
		Kind:       kind,
		RateBps:    input.RateBps,
		IsDefault:  input.IsDefault,
		Active:     true,
	}
	if err := s.repo.Create(rate); err != nil {
		return nil, err
	}
	return rate, nil
}

func (s *service) List(businessID uuid.UUID) ([]TaxRate, error) {
	return s.repo.List(businessID)
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*TaxRate, error) {
	rate, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, err
	}
	if input.Name != nil {
		rate.Name = strings.TrimSpace(*input.Name)
	}
	if input.RateBps != nil {
		rate.RateBps = *input.RateBps
	}
	if input.IsDefault != nil {
		rate.IsDefault = *input.IsDefault
	}
	if input.Active != nil {
		rate.Active = *input.Active
		if !rate.Active {
			rate.IsDefault = false
		}
	}
	if err := validate(rate.Name, rate.Kind, rate.RateBps); err != nil {
		return nil, err
	}
	if err := s.repo.Update(rate); err != nil {
		return nil, err
	}
	return rate, nil
}

func (s *service) Delete(id, businessID uuid.UUID) error {
	return s.repo.Deactivate(id, businessID)
}
