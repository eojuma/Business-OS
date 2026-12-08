package taxrates

import (
	"testing"

	"github.com/google/uuid"
)

type testRepository struct {
	rates   map[uuid.UUID]*TaxRate
	created *TaxRate
	updated *TaxRate
}

func newTestRepository() *testRepository {
	return &testRepository{rates: make(map[uuid.UUID]*TaxRate)}
}

func (r *testRepository) Create(rate *TaxRate) error {
	if rate.ID == uuid.Nil {
		rate.ID = uuid.New()
	}
	r.created = rate
	r.rates[rate.ID] = rate
	return nil
}

func (r *testRepository) FindByID(id, businessID uuid.UUID) (*TaxRate, error) {
	rate, ok := r.rates[id]
	if !ok || rate.BusinessID != businessID {
		return nil, ErrTaxRateNotFound
	}
	return rate, nil
}

func (r *testRepository) List(uuid.UUID) ([]TaxRate, error) { return nil, nil }

func (r *testRepository) Update(rate *TaxRate) error {
	r.updated = rate
	r.rates[rate.ID] = rate
	return nil
}

func (r *testRepository) Deactivate(id, businessID uuid.UUID) error {
	rate, ok := r.rates[id]
	if !ok || rate.BusinessID != businessID {
		return ErrTaxRateNotFound
	}
	rate.Active = false
	rate.IsDefault = false
	return nil
}

func (r *testRepository) FindDefault(uuid.UUID, Kind) (*TaxRate, error) {
	return nil, ErrTaxRateNotFound
}
func (r *testRepository) DefaultRate(uuid.UUID, Kind) (int64, error) { return 0, nil }

func TestCreateTaxRateValidatesAndDefaults(t *testing.T) {
	repo := newTestRepository()
	service := NewService(repo)
	rate, err := service.Create(CreateInput{BusinessID: uuid.New(), Name: " VAT 16% ", Kind: KindVAT, RateBps: 1600})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if rate.Name != "VAT 16%" || rate.Kind != KindVAT || !rate.Active {
		t.Fatalf("unexpected rate: %+v", rate)
	}
}

func TestCreateTaxRateRejectsInvalidValues(t *testing.T) {
	service := NewService(newTestRepository())
	cases := []CreateInput{
		{Name: "", Kind: KindVAT, RateBps: 1600},
		{Name: "VAT", Kind: "sales", RateBps: 1600},
		{Name: "VAT", Kind: KindVAT, RateBps: 10001},
	}
	for _, input := range cases {
		if _, err := service.Create(input); err == nil {
			t.Fatalf("expected error for %+v", input)
		}
	}
}

func TestUpdateTaxRateCanDisableDefault(t *testing.T) {
	repo := newTestRepository()
	service := NewService(repo)
	businessID := uuid.New()
	rate, err := service.Create(CreateInput{BusinessID: businessID, Name: "VAT", Kind: KindVAT, RateBps: 1600, IsDefault: true})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	inactive := false
	updated, err := service.Update(rate.ID, businessID, UpdateInput{Active: &inactive})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Active || updated.IsDefault {
		t.Fatalf("disabled rate must not be default: %+v", updated)
	}
}
