package search

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeRepository struct {
	candidates []Candidate
	err        error
	gotTypes   []EntityType
	gotLimit   int
}

func (r *fakeRepository) Search(_ context.Context, _ uuid.UUID, _ string, types []EntityType, perTypeLimit int) ([]Candidate, error) {
	r.gotTypes = append([]EntityType(nil), types...)
	r.gotLimit = perTypeLimit
	return r.candidates, r.err
}

func candidate(entity EntityType, title string, aliases ...string) Candidate {
	return Candidate{Type: entity, ID: uuid.New(), Title: title, Aliases: aliases}
}

func TestSearchRanksExactPrefixWordAndSubstringMatches(t *testing.T) {
	repo := &fakeRepository{candidates: []Candidate{
		candidate(EntityProduct, "Cement bag"),
		candidate(EntityProduct, "Cement"),
		candidate(EntityProduct, "Portland Cement"),
		candidate(EntityProduct, "CEM-50 Cement"),
	}}
	results, err := NewService(repo).Search(context.Background(), uuid.New(), "owner", "cement", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Cement", "Cement bag", "CEM-50 Cement", "Portland Cement"}
	if len(results) != len(want) {
		t.Fatalf("results = %d, want %d", len(results), len(want))
	}
	for i, title := range want {
		if results[i].Title != title {
			t.Fatalf("result %d = %q, want %q", i, results[i].Title, title)
		}
	}
}

func TestSearchRankingUsesAliasesAndStableTieBreakers(t *testing.T) {
	repo := &fakeRepository{candidates: []Candidate{
		candidate(EntityCustomer, "Zeta", "zeta@example.com"),
		candidate(EntityCustomer, "Alpha Ltd", "alpha@example.com"),
		candidate(EntityPurchase, "PO-2026-0042", "Zeta"),
	}}
	results, err := NewService(repo).Search(context.Background(), uuid.New(), "owner", "zeta", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	if results[0].Title != "Zeta" || results[0].Type != EntityCustomer {
		t.Fatalf("first result = %+v", results[0])
	}
	if results[1].Title != "PO-2026-0042" {
		t.Fatalf("second result = %+v", results[1])
	}
}

func TestSearchReturnsEmptySliceWhenNothingMatches(t *testing.T) {
	results, err := NewService(&fakeRepository{}).Search(context.Background(), uuid.New(), "owner", "missing", 10)
	if err != nil {
		t.Fatal(err)
	}
	if results == nil || len(results) != 0 {
		t.Fatalf("results = %#v, want non-nil empty slice", results)
	}
}

func TestSearchFiltersEntitiesByRole(t *testing.T) {
	tests := []struct {
		role string
		want []EntityType
	}{
		{
			role: "owner",
			want: []EntityType{EntityProduct, EntityCustomer, EntitySupplier, EntitySale, EntityPurchase},
		},
		{
			role: "cashier",
			want: []EntityType{EntityProduct, EntityCustomer, EntitySupplier, EntitySale},
		},
		{
			role: "warehouse",
			want: []EntityType{EntityProduct, EntitySupplier, EntityPurchase},
		},
		{
			role: "accountant",
			want: []EntityType{EntityProduct, EntityCustomer, EntitySupplier, EntitySale, EntityPurchase},
		},
		{
			role: "unknown",
			want: []EntityType{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			repo := &fakeRepository{}
			results, err := NewService(repo).Search(context.Background(), uuid.New(), tt.role, "acme", 5)
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != 0 {
				t.Fatalf("results = %d, want 0", len(results))
			}
			if len(repo.gotTypes) != len(tt.want) {
				t.Fatalf("types = %v, want %v", repo.gotTypes, tt.want)
			}
			for i, entity := range tt.want {
				if repo.gotTypes[i] != entity {
					t.Fatalf("types[%d] = %q, want %q", i, repo.gotTypes[i], entity)
				}
			}
			if len(tt.want) > 0 && repo.gotLimit != 5 {
				t.Fatalf("per-type limit = %d, want 5", repo.gotLimit)
			}
		})
	}
}

func TestSearchValidatesQueryAndLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		limit int
		want  error
	}{
		{name: "empty query", query: "", want: ErrInvalidQuery},
		{name: "one character", query: "a", want: ErrInvalidQuery},
		{name: "too long", query: string(make([]rune, MaxQueryLength+1)), want: ErrInvalidQuery},
		{name: "zero limit defaults", query: "ab", limit: 0},
		{name: "negative limit", query: "ab", limit: -1, want: ErrInvalidLimit},
		{name: "limit too high", query: "ab", limit: MaxLimit + 1, want: ErrInvalidLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results, err := NewService(&fakeRepository{}).Search(context.Background(), uuid.New(), "owner", tc.query, tc.limit)
			if tc.want == nil {
				if err != nil || results == nil {
					t.Fatalf("Search = %#v, %v; want empty results and nil error", results, err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSearchRepositoryError(t *testing.T) {
	queryError := errors.New("query failed")
	results, err := NewService(&fakeRepository{err: queryError}).Search(context.Background(), uuid.New(), "owner", "acme", 10)
	if results != nil || !errors.Is(err, queryError) {
		t.Fatalf("Search = %#v, %v; want nil and %v", results, err, queryError)
	}
}
