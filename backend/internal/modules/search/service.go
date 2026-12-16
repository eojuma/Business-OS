package search

import (
	"context"
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/businessos/backend/internal/shared/permissions"
	"github.com/google/uuid"
)

const (
	// MinQueryLength keeps single-letter searches from returning noisy results.
	MinQueryLength = 2
	// MaxQueryLength bounds the pattern sent to PostgreSQL.
	MaxQueryLength = 100
	// DefaultLimit is used when the client omits a limit.
	DefaultLimit = 10
	// MaxLimit caps the number of results returned by the endpoint.
	MaxLimit = 20
)

var (
	// ErrInvalidQuery is returned when the trimmed query is too short or long.
	ErrInvalidQuery = errors.New("query must be between 2 and 100 characters")
	// ErrInvalidLimit is returned when the requested limit is out of range.
	ErrInvalidLimit = errors.New("limit must be between 1 and 20")
)

// Service ranks matching records and applies role-based entity filtering.
type Service interface {
	Search(ctx context.Context, businessID uuid.UUID, role, query string, limit int) ([]Result, error)
}

type service struct {
	repo Repository
}

// NewService creates a search service.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

// entityPermissions keeps search visibility aligned with each module's read
// permission. The route itself only requires an authenticated account.
var entityPermissions = map[EntityType]permissions.Permission{
	EntityProduct:  permissions.ProductRead,
	EntityCustomer: permissions.CustomerRead,
	EntitySupplier: permissions.SupplierRead,
	EntitySale:     permissions.SalesRead,
	EntityPurchase: permissions.PurchaseRead,
}

// Search returns up to limit ranked results across every entity the role can
// read. A query that matches nothing returns an empty slice, never nil.
func (s *service) Search(ctx context.Context, businessID uuid.UUID, role, query string, limit int) ([]Result, error) {
	query = strings.TrimSpace(query)
	length := utf8.RuneCountInString(query)
	if length < MinQueryLength || length > MaxQueryLength {
		return nil, ErrInvalidQuery
	}
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > MaxLimit {
		return nil, ErrInvalidLimit
	}

	types := allowedTypes(role)
	if len(types) == 0 {
		return []Result{}, nil
	}

	candidates, err := s.repo.Search(ctx, businessID, query, types, limit)
	if err != nil {
		return nil, err
	}
	return rankCandidates(query, candidates, limit), nil
}

// allowedTypes preserves a stable order so equal-ranked results are
// deterministic across calls.
func allowedTypes(role string) []EntityType {
	ordered := []EntityType{EntityProduct, EntityCustomer, EntitySupplier, EntitySale, EntityPurchase}
	types := make([]EntityType, 0, len(ordered))
	for _, entity := range ordered {
		if permissions.Allows(role, entityPermissions[entity]) {
			types = append(types, entity)
		}
	}
	return types
}

type scoredCandidate struct {
	candidate Candidate
	score     int
}

// rankCandidates scores title and alias matches, then applies deterministic
// tie-breakers. The ranking tiers are deliberately simple so users can predict
// why an exact or prefix match appears first.
func rankCandidates(query string, candidates []Candidate, limit int) []Result {
	if len(candidates) == 0 {
		return []Result{}
	}

	scored := make([]scoredCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		score := fieldScore(query, candidate.Title)
		for _, alias := range candidate.Aliases {
			aliasScore := fieldScore(query, alias)
			// A title match should outrank another record's alias match at the
			// same tier, so exact alias matches cap just below exact titles.
			if aliasScore == 100 {
				aliasScore = 90
			}
			if aliasScore > score {
				score = aliasScore
			}
		}
		if score == 0 {
			continue
		}
		scored = append(scored, scoredCandidate{candidate: candidate, score: score})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		left, right := scored[i], scored[j]
		if left.score != right.score {
			return left.score > right.score
		}
		leftTitle := strings.ToLower(left.candidate.Title)
		rightTitle := strings.ToLower(right.candidate.Title)
		if leftTitle != rightTitle {
			return leftTitle < rightTitle
		}
		if left.candidate.Type != right.candidate.Type {
			return left.candidate.Type < right.candidate.Type
		}
		return left.candidate.ID.String() < right.candidate.ID.String()
	})

	if len(scored) > limit {
		scored = scored[:limit]
	}
	results := make([]Result, len(scored))
	for i, item := range scored {
		results[i] = Result{
			Type:      item.candidate.Type,
			ID:        item.candidate.ID,
			Title:     item.candidate.Title,
			Subtitle:  item.candidate.Subtitle,
			Reference: item.candidate.Reference,
			InvoiceID: item.candidate.InvoiceID,
		}
	}
	return results
}

// fieldScore returns 100 for an exact match, 80 for a prefix, 65 for a word
// prefix and 50 for a substring. Punctuation separates words, so a query such
// as "2026" matches the "2026" token in "PO-2026-0001".
func fieldScore(query, field string) int {
	query = strings.ToLower(strings.TrimSpace(query))
	field = strings.ToLower(strings.TrimSpace(field))
	if query == "" || field == "" {
		return 0
	}
	if field == query {
		return 100
	}
	if strings.HasPrefix(field, query) {
		return 80
	}
	for _, token := range strings.FieldsFunc(field, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if strings.HasPrefix(token, query) {
			return 65
		}
	}
	if strings.Contains(field, query) {
		return 50
	}
	return 0
}
