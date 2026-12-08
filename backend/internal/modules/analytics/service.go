package analytics

import (
	"errors"
	"github.com/google/uuid"
	"time"
)

var ErrInvalidRange = errors.New("from date must not be after to date")

type Service interface {
	Overview(uuid.UUID, time.Time, time.Time, *uuid.UUID) (*Overview, error)
	TopProducts(uuid.UUID, time.Time, time.Time, int, *uuid.UUID) ([]ProductPerformance, error)
	SlowMoving(uuid.UUID, int, *uuid.UUID) ([]SlowMovingProduct, error)
}
type service struct{ repo Repository }

func NewService(repo Repository) Service { return &service{repo: repo} }
func (s *service) Overview(id uuid.UUID, from, to time.Time, locationID *uuid.UUID) (*Overview, error) {
	if from.After(to) {
		return nil, ErrInvalidRange
	}
	return s.repo.Overview(id, from, to, locationID)
}
func (s *service) TopProducts(id uuid.UUID, from, to time.Time, limit int, locationID *uuid.UUID) ([]ProductPerformance, error) {
	if from.After(to) {
		return nil, ErrInvalidRange
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return s.repo.TopProducts(id, from, to, limit, locationID)
}
func (s *service) SlowMoving(id uuid.UUID, days int, locationID *uuid.UUID) ([]SlowMovingProduct, error) {
	if days < 1 {
		days = 60
	}
	return s.repo.SlowMoving(id, time.Now().AddDate(0, 0, -days), locationID)
}
