package suppliers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/businessos/backend/internal/shared/events"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrSupplierNotFound      = errors.New("supplier not found")
	ErrInvalidPayment        = errors.New("payment amount must be positive")
	ErrPaymentExceedsBalance = errors.New("payment exceeds supplier outstanding balance")
	ErrInvalidPaymentTerms   = errors.New("invalid payment terms")
	ErrSupplierHasPurchases  = errors.New("supplier has purchases and cannot be archived")
	ErrAgingTotalOverflow    = errors.New("supplier aging total exceeds the supported amount")
	ErrInvalidScorecardRange = errors.New("scorecard months must be between 1 and 24")
	ErrInvalidQualityRating  = errors.New("quality rating must be between 0 and 5")
)

type CreateInput struct {
	BusinessID                  uuid.UUID
	Name, Phone, Email, Address string
	PaymentTerms                string
}

type UpdateInput struct {
	Name, Phone, Email, Address *string
	PaymentTerms                *string
}

type Service interface {
	Create(CreateInput) (*Supplier, error)
	Get(id, businessID uuid.UUID) (*Supplier, error)
	List(businessID uuid.UUID, includeArchived bool) ([]Supplier, error)
	ListPaginated(businessID uuid.UUID, page, limit int, search string, includeArchived bool) ([]Supplier, int64, error)
	GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) (*AgingReport, error)
	GetScorecard(ctx context.Context, businessID, supplierID uuid.UUID, months int, now time.Time) (*SupplierScorecard, error)
	UpdateQuality(id, businessID uuid.UUID, rating int, note string) (*Supplier, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*Supplier, error)
	Delete(id, businessID uuid.UUID) error
	Restore(id, businessID uuid.UUID) (*Supplier, error)
	RecordPayment(id, businessID uuid.UUID, amount int64, note string) (*Supplier, error)
	ListPayments(id, businessID uuid.UUID) ([]Payment, error)
}

type service struct {
	repo      Repository
	publisher events.Publisher
}

func NewService(repo Repository, publishers ...events.Publisher) Service {
	return &service{repo: repo, publisher: events.First(publishers...)}
}

func (s *service) Create(input CreateInput) (*Supplier, error) {
	terms := input.PaymentTerms
	if terms == "" {
		terms = PaymentTermsDefault
	}
	if !IsValidPaymentTerms(terms) {
		return nil, ErrInvalidPaymentTerms
	}
	supplier := &Supplier{BusinessID: input.BusinessID, Name: input.Name, Phone: input.Phone, Email: input.Email, Address: input.Address, PaymentTerms: terms}
	return supplier, s.repo.Create(supplier)
}

func (s *service) Get(id, businessID uuid.UUID) (*Supplier, error) {
	supplier, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrSupplierNotFound
	}
	return supplier, nil
}

func (s *service) List(businessID uuid.UUID, includeArchived bool) ([]Supplier, error) {
	return s.repo.List(businessID, includeArchived)
}

func (s *service) ListPaginated(businessID uuid.UUID, page, limit int, search string, includeArchived bool) ([]Supplier, int64, error) {
	return s.repo.ListPaginated(businessID, page, limit, strings.TrimSpace(search), includeArchived)
}

func (s *service) GetAging(ctx context.Context, businessID uuid.UUID, asOf time.Time) (*AgingReport, error) {
	rows, err := s.repo.GetAging(ctx, businessID, asOf.UTC())
	if err != nil {
		return nil, err
	}
	report := &AgingReport{
		AsOf:    asOf.UTC(),
		Current: []AgingSupplier{}, Days1To30: []AgingSupplier{},
		Days31To60: []AgingSupplier{}, Days61To90: []AgingSupplier{}, Days90Plus: []AgingSupplier{},
		Totals: map[AgingBucket]int64{
			AgingCurrent: 0, AgingDays1To30: 0, AgingDays31To60: 0, AgingDays61To90: 0, AgingDays90Plus: 0,
		},
	}
	for _, row := range rows {
		var bucket *[]AgingSupplier
		switch row.Bucket {
		case AgingCurrent:
			bucket = &report.Current
		case AgingDays1To30:
			bucket = &report.Days1To30
		case AgingDays31To60:
			bucket = &report.Days31To60
		case AgingDays61To90:
			bucket = &report.Days61To90
		case AgingDays90Plus:
			bucket = &report.Days90Plus
		default:
			return nil, fmt.Errorf("unknown supplier aging bucket %q", row.Bucket)
		}
		if row.OutstandingBalance > math.MaxInt64-report.Totals[row.Bucket] {
			return nil, ErrAgingTotalOverflow
		}
		*bucket = append(*bucket, row)
		report.Totals[row.Bucket] += row.OutstandingBalance
	}
	return report, nil
}

func round1(value float64) float64 {
	return math.Round(value*10) / 10
}

func percent(part, total int64) *float64 {
	if total <= 0 {
		return nil
	}
	value := round1(float64(part) / float64(total) * 100)
	return &value
}

func normalizeRating(rating *int) *float64 {
	if rating == nil || *rating < 1 || *rating > 5 {
		return nil
	}
	value := round1(float64(*rating-1) / 4 * 100)
	return &value
}

func averageScores(scores ...*float64) *float64 {
	var total float64
	var count int
	for _, score := range scores {
		if score != nil {
			total += *score
			count++
		}
	}
	if count == 0 {
		return nil
	}
	value := round1(total / float64(count))
	return &value
}

func buildPriceScorecard(lines []PriceLine) PriceScorecard {
	products := make([]ProductPriceHistory, 0)
	indexes := make(map[uuid.UUID]int)
	for _, line := range lines {
		idx, ok := indexes[line.ProductID]
		if !ok {
			idx = len(products)
			indexes[line.ProductID] = idx
			products = append(products, ProductPriceHistory{
				ProductID:   line.ProductID,
				ProductName: line.ProductName,
				MinCost:     line.UnitCost,
				MaxCost:     line.UnitCost,
			})
		}
		product := &products[idx]
		product.Points = append(product.Points, PricePoint{
			PurchasedAt: line.PurchasedAt,
			UnitCost:    line.UnitCost,
			Quantity:    line.Quantity,
		})
	}

	var weightedChange, weightTotal float64
	for idx := range products {
		product := &products[idx]
		var weightedCost, quantityTotal float64
		for _, point := range product.Points {
			if point.UnitCost < product.MinCost {
				product.MinCost = point.UnitCost
			}
			if point.UnitCost > product.MaxCost {
				product.MaxCost = point.UnitCost
			}
			weightedCost += float64(point.UnitCost) * float64(point.Quantity)
			quantityTotal += float64(point.Quantity)
		}
		if quantityTotal > 0 {
			product.AverageCost = int64(math.Round(weightedCost / quantityTotal))
		} else if len(product.Points) > 0 {
			product.AverageCost = product.Points[len(product.Points)-1].UnitCost
		}
		if len(product.Points) > 0 {
			product.LastCost = product.Points[len(product.Points)-1].UnitCost
			product.PurchaseCount = int64(len(product.Points))
		}
		if len(product.Points) >= 2 {
			previous := product.Points[len(product.Points)-2].UnitCost
			if previous > 0 {
				variance := round1(float64(product.LastCost-previous) / float64(previous) * 100)
				product.VariancePct = &variance
			}
			if product.AverageCost > 0 {
				spread := round1(float64(product.MaxCost-product.MinCost) / float64(product.AverageCost) * 100)
				product.RangePct = &spread
			}
		}

		// Consecutive price changes are weighted by the quantity bought at the
		// later price, so large orders influence stability more than small ones.
		for i := 1; i < len(product.Points); i++ {
			previous := product.Points[i-1].UnitCost
			if previous <= 0 {
				continue
			}
			change := math.Abs(float64(product.Points[i].UnitCost-previous)) / float64(previous) * 100
			weight := math.Max(float64(product.Points[i].Quantity), 1)
			weightedChange += change * weight
			weightTotal += weight
		}

		if len(product.Points) > 20 {
			product.Points = product.Points[len(product.Points)-20:]
		}
	}

	scorecard := PriceScorecard{Products: products}
	if weightTotal > 0 {
		score := round1(math.Max(0, 100-weightedChange/weightTotal))
		scorecard.StabilityScore = &score
	}
	return scorecard
}

func buildScoreTrends(from, to time.Time, delivery []DeliveryTrendRow, quality []QualityTrendRow) []ScoreTrend {
	deliveryByMonth := make(map[string]DeliveryTrendRow, len(delivery))
	for _, row := range delivery {
		deliveryByMonth[row.Month.UTC().Format("2006-01")] = row
	}
	qualityByMonth := make(map[string]QualityTrendRow, len(quality))
	for _, row := range quality {
		qualityByMonth[row.Month.UTC().Format("2006-01")] = row
	}

	last := time.Date(to.UTC().Year(), to.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	trends := make([]ScoreTrend, 0)
	for month := time.Date(from.UTC().Year(), from.UTC().Month(), 1, 0, 0, 0, 0, time.UTC); !month.After(last); month = month.AddDate(0, 1, 0) {
		key := month.Format("2006-01")
		deliveryRow := deliveryByMonth[key]
		qualityRow := qualityByMonth[key]
		trends = append(trends, ScoreTrend{
			Month:         key,
			Delivered:     deliveryRow.Delivered,
			OnTime:        deliveryRow.OnTime,
			OnTimeRate:    percent(deliveryRow.OnTime, deliveryRow.Delivered),
			OrderedUnits:  qualityRow.OrderedUnits,
			RejectedUnits: qualityRow.RejectedUnits,
			AccuracyRate:  percent(max(int64(0), qualityRow.OrderedUnits-qualityRow.RejectedUnits), qualityRow.OrderedUnits),
		})
	}
	return trends
}

func overallScore(delivery, price, quality *float64) (*float64, string) {
	type component struct {
		score  *float64
		weight float64
	}
	components := []component{{delivery, 0.4}, {price, 0.3}, {quality, 0.3}}
	var total, weightTotal float64
	for _, item := range components {
		if item.score != nil {
			total += *item.score * item.weight
			weightTotal += item.weight
		}
	}
	if weightTotal == 0 {
		return nil, ""
	}
	score := round1(total / weightTotal)
	grade := "D"
	switch {
	case score >= 85:
		grade = "A"
	case score >= 70:
		grade = "B"
	case score >= 55:
		grade = "C"
	}
	return &score, grade
}

func (s *service) GetScorecard(ctx context.Context, businessID, supplierID uuid.UUID, months int, now time.Time) (*SupplierScorecard, error) {
	if months < 1 || months > 24 {
		return nil, ErrInvalidScorecardRange
	}
	supplier, err := s.repo.FindByID(supplierID, businessID)
	if err != nil {
		return nil, ErrSupplierNotFound
	}

	to := now.UTC()
	from := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)
	data, err := s.repo.GetScorecardData(ctx, businessID, supplierID, from, to)
	if err != nil {
		return nil, err
	}

	delivery := DeliveryScorecard{
		EvaluatedPurchases: data.Delivery.Evaluated,
		OnTime:             data.Delivery.OnTime,
		Late:               data.Delivery.Late,
		OnTimeRate:         percent(data.Delivery.OnTime, data.Delivery.Evaluated),
		Pending:            data.Delivery.Pending,
	}
	if data.Delivery.Late > 0 {
		delivery.AverageDaysLate = round1(float64(data.Delivery.DaysLate) / float64(data.Delivery.Late))
	}

	price := buildPriceScorecard(data.PriceLines)
	rejected := min(data.Quality.RejectedUnits, data.Quality.OrderedUnits)
	quality := QualityScorecard{
		ManualRating:  supplier.QualityRating,
		ManualNote:    supplier.QualityNote,
		OrderedUnits:  data.Quality.OrderedUnits,
		RejectedUnits: rejected,
		AccuracyRate:  percent(data.Quality.OrderedUnits-rejected, data.Quality.OrderedUnits),
	}
	quality.Score = averageScores(normalizeRating(supplier.QualityRating), quality.AccuracyRate)

	overall, grade := overallScore(delivery.OnTimeRate, price.StabilityScore, quality.Score)
	return &SupplierScorecard{
		SupplierID:   supplier.ID,
		SupplierName: supplier.Name,
		Period:       ScorecardPeriod{From: from, To: to, Months: months},
		OverallScore: overall,
		Grade:        grade,
		Delivery:     delivery,
		Price:        price,
		Quality:      quality,
		Trends:       buildScoreTrends(from, to, data.DeliveryTrends, data.QualityTrends),
	}, nil
}

func (s *service) UpdateQuality(id, businessID uuid.UUID, rating int, note string) (*Supplier, error) {
	if rating < 0 || rating > 5 {
		return nil, ErrInvalidQualityRating
	}
	var stored *int
	if rating > 0 {
		stored = &rating
	}
	supplier, err := s.repo.UpdateQuality(id, businessID, stored, strings.TrimSpace(note))
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrSupplierNotFound) {
		return nil, ErrSupplierNotFound
	}
	return supplier, err
}

func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*Supplier, error) {
	supplier, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrSupplierNotFound
	}
	if input.Name != nil {
		supplier.Name = *input.Name
	}
	if input.Phone != nil {
		supplier.Phone = *input.Phone
	}
	if input.Email != nil {
		supplier.Email = *input.Email
	}
	if input.Address != nil {
		supplier.Address = *input.Address
	}
	if input.PaymentTerms != nil {
		if !IsValidPaymentTerms(*input.PaymentTerms) {
			return nil, ErrInvalidPaymentTerms
		}
		supplier.PaymentTerms = *input.PaymentTerms
	}
	return supplier, s.repo.Update(supplier)
}

func (s *service) Delete(id, businessID uuid.UUID) error {
	err := s.repo.Delete(id, businessID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSupplierNotFound
	}
	return err
}

func (s *service) Restore(id, businessID uuid.UUID) (*Supplier, error) {
	if err := s.repo.Restore(id, businessID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, ErrSupplierNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return s.Get(id, businessID)
}

func (s *service) RecordPayment(id, businessID uuid.UUID, amount int64, note string) (*Supplier, error) {
	if amount <= 0 {
		return nil, ErrInvalidPayment
	}
	supplier, err := s.repo.RecordPayment(id, businessID, &Payment{Amount: amount, Note: note})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSupplierNotFound
	}
	if err != nil {
		return nil, err
	}
	if supplier != nil {
		events.PublishBestEffort(s.publisher, events.Event{
			BusinessID: businessID,
			Type:       events.TypePaymentRecorded,
			Data: map[string]any{
				"supplier_id":         id,
				"amount":              amount,
				"note":                note,
				"outstanding_balance": supplier.OutstandingBalance,
			},
		})
	}
	return supplier, nil
}
func (s *service) ListPayments(id, businessID uuid.UUID) ([]Payment, error) {
	return s.repo.ListPayments(id, businessID)
}
