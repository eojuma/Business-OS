package analytics

import (
	"errors"
	"github.com/google/uuid"
	"time"
)

var ErrInvalidRange = errors.New("from date must not be after to date")

type SeriesPoint struct {
	Period  string
	Revenue int64
	Units   int64
	Profit  int64
}

type PeriodMetrics struct {
	Revenue   int64
	Units     int64
	Profit    int64
	Margin    float64
	SaleCount int64
}

type PeriodChange struct {
	RevenuePct float64
	UnitsPct   float64
	ProfitPct  float64
	MarginPct  float64
}

type Comparison struct {
	Period1 PeriodMetrics
	Period2 PeriodMetrics
	Change  PeriodChange
}

type Service interface {
	Overview(uuid.UUID, time.Time, time.Time) (*Overview, error)
	TopProducts(uuid.UUID, time.Time, time.Time, int) ([]ProductPerformance, error)
	SlowMoving(uuid.UUID, int) ([]SlowMovingProduct, error)
	SalesSeries(uuid.UUID, time.Time, time.Time, string) ([]SeriesPoint, error)
	ComparePeriods(uuid.UUID, time.Time, time.Time, time.Time, time.Time) (*Comparison, error)
}
type service struct{ repo Repository }

func NewService(repo Repository) Service { return &service{repo: repo} }
func (s *service) Overview(id uuid.UUID, from, to time.Time) (*Overview, error) {
	if from.After(to) {
		return nil, ErrInvalidRange
	}
	return s.repo.Overview(id, from, to)
}
func (s *service) TopProducts(id uuid.UUID, from, to time.Time, limit int) ([]ProductPerformance, error) {
	if from.After(to) {
		return nil, ErrInvalidRange
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.TopProducts(id, from, to, limit)
}
func (s *service) SlowMoving(id uuid.UUID, days int) ([]SlowMovingProduct, error) {
	if days < 1 {
		days = 60
	}
	return s.repo.SlowMoving(id, time.Now().AddDate(0, 0, -days))
}
func (s *service) SalesSeries(id uuid.UUID, from, to time.Time, granularity string) ([]SeriesPoint, error) {
	if from.After(to) {
		return nil, ErrInvalidRange
	}
	return s.repo.SalesSeries(id, from, to, granularity)
}
func (s *service) ComparePeriods(id uuid.UUID, from1, to1, from2, to2 time.Time) (*Comparison, error) {
	if from1.After(to1) || from2.After(to2) {
		return nil, ErrInvalidRange
	}
	return s.repo.ComparePeriods(id, from1, to1, from2, to2)
}
