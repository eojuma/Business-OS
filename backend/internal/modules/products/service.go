package products

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrProductNotFound     = errors.New("product not found")
	ErrInvalidPrice        = errors.New("price cannot be negative")
	ErrSupplierNotFound    = errors.New("preferred supplier not found")
	ErrInvalidReorderSetup = errors.New("reorder point and quantity cannot be negative")
	ErrTaxRateNotFound     = errors.New("tax rate not found")
	ErrDuplicateBarcode    = errors.New("barcode already belongs to another product")
	ErrBarcodeNotFound     = errors.New("barcode not found")
)

// SupplierValidator confirms a preferred supplier belongs to the business.
type SupplierValidator interface {
	SupplierExists(businessID, supplierID uuid.UUID) (bool, error)
}

type CreateInput struct {
	BusinessID       uuid.UUID
	Name             string
	Category         string
	Unit             string
	Price            int64 // cents
	SKU              string
	Barcode          string
	SupplierID       *uuid.UUID
	ReorderPoint     *int64
	ReorderQuantity  *int64
	TaxRateID        *uuid.UUID
	PriceIncludesTax bool
}

type UpdateInput struct {
	Name             *string
	Category         *string
	Unit             *string
	Price            *int64
	SKU              *string
	Barcode          *string
	SupplierID       *uuid.UUID
	ReorderPoint     *int64
	ReorderQuantity  *int64
	TaxRateID        *uuid.UUID
	PriceIncludesTax *bool
	ClearTaxRate     bool
}

type Service interface {
	Create(input CreateInput) (*Product, error)
	Get(id, businessID uuid.UUID) (*Product, error)
	List(businessID uuid.UUID) ([]Product, error)
	Update(id, businessID uuid.UUID, input UpdateInput) (*Product, error)
	Delete(id, businessID uuid.UUID) error
	LookupByBarcode(businessID uuid.UUID, code string) (*Product, error)
}

type service struct {
	repo      Repository
	suppliers SupplierValidator
}

// NewService creates a new product service with the given repository.
func NewService(repo Repository, suppliers SupplierValidator) Service {
	return &service{repo: repo, suppliers: suppliers}
}

// validateReorderSetup checks reorder values and that a preferred supplier, if
// given, belongs to the business.
func (s *service) validateReorderSetup(businessID uuid.UUID, supplierID *uuid.UUID, reorderPoint, reorderQuantity *int64) error {
	if (reorderPoint != nil && *reorderPoint < 0) || (reorderQuantity != nil && *reorderQuantity < 0) {
		return ErrInvalidReorderSetup
	}
	if supplierID == nil {
		return nil
	}
	if s.suppliers == nil {
		return ErrSupplierNotFound
	}
	ok, err := s.suppliers.SupplierExists(businessID, *supplierID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrSupplierNotFound
	}
	return nil
}

// validateTaxRate checks an optional product VAT rate.
func (s *service) validateTaxRate(businessID uuid.UUID, taxRateID *uuid.UUID) error {
	if taxRateID == nil {
		return nil
	}
	ok, err := s.repo.ValidateTaxRate(businessID, *taxRateID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrTaxRateNotFound
	}
	return nil
}

// validateBarcode trims and enforces a unique nonempty barcode per business.
func (s *service) validateBarcode(businessID uuid.UUID, barcode string, excludeID *uuid.UUID) (string, error) {
	barcode = strings.TrimSpace(barcode)
	if barcode == "" {
		return "", nil
	}
	var exclude uuid.UUID
	if excludeID != nil {
		exclude = *excludeID
	}
	exists, err := s.repo.BarcodeExists(businessID, barcode, exclude)
	if err != nil {
		return "", err
	}
	if exists {
		return "", ErrDuplicateBarcode
	}
	return barcode, nil
}

// Create creates a new product with the given input.
func (s *service) Create(input CreateInput) (*Product, error) {
	if input.Price < 0 {
		return nil, ErrInvalidPrice
	}
	if err := s.validateReorderSetup(input.BusinessID, input.SupplierID, input.ReorderPoint, input.ReorderQuantity); err != nil {
		return nil, err
	}
	if err := s.validateTaxRate(input.BusinessID, input.TaxRateID); err != nil {
		return nil, err
	}
	barcode, err := s.validateBarcode(input.BusinessID, input.Barcode, nil)
	if err != nil {
		return nil, err
	}

	p := &Product{
		BusinessID:       input.BusinessID,
		Name:             input.Name,
		Category:         input.Category,
		Unit:             input.Unit,
		Price:            input.Price,
		SKU:              input.SKU,
		Barcode:          barcode,
		SupplierID:       input.SupplierID,
		ReorderPoint:     input.ReorderPoint,
		ReorderQuantity:  input.ReorderQuantity,
		TaxRateID:        input.TaxRateID,
		PriceIncludesTax: input.PriceIncludesTax,
	}

	if err := s.repo.Create(p); err != nil {
		return nil, err
	}
	return p, nil
}

// Get retrieves a product by ID for the given business.
func (s *service) Get(id, businessID uuid.UUID) (*Product, error) {
	p, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrProductNotFound
	}
	return p, nil
}

// List returns all products for the given business.
func (s *service) List(businessID uuid.UUID) ([]Product, error) {
	return s.repo.List(businessID)
}

// Update updates a product with the given input.
func (s *service) Update(id, businessID uuid.UUID, input UpdateInput) (*Product, error) {
	p, err := s.repo.FindByID(id, businessID)
	if err != nil {
		return nil, ErrProductNotFound
	}

	if input.Price != nil {
		if *input.Price < 0 {
			return nil, ErrInvalidPrice
		}
		p.Price = *input.Price
	}
	if input.Name != nil {
		p.Name = *input.Name
	}
	if input.Category != nil {
		p.Category = *input.Category
	}
	if input.Unit != nil {
		p.Unit = *input.Unit
	}
	if input.SKU != nil {
		p.SKU = *input.SKU
	}
	if input.Barcode != nil {
		barcode, err := s.validateBarcode(businessID, *input.Barcode, &p.ID)
		if err != nil {
			return nil, err
		}
		p.Barcode = barcode
	}
	if err := s.validateReorderSetup(businessID, input.SupplierID, input.ReorderPoint, input.ReorderQuantity); err != nil {
		return nil, err
	}
	if input.SupplierID != nil {
		p.SupplierID = input.SupplierID
	}
	if input.ReorderPoint != nil {
		p.ReorderPoint = input.ReorderPoint
	}
	if input.ReorderQuantity != nil {
		p.ReorderQuantity = input.ReorderQuantity
	}
	if input.ClearTaxRate {
		p.TaxRateID = nil
	} else {
		if err := s.validateTaxRate(businessID, input.TaxRateID); err != nil {
			return nil, err
		}
		if input.TaxRateID != nil {
			p.TaxRateID = input.TaxRateID
		}
	}
	if input.PriceIncludesTax != nil {
		p.PriceIncludesTax = *input.PriceIncludesTax
	}

	if err := s.repo.Update(p); err != nil {
		return nil, err
	}
	return p, nil
}

// Delete deletes a product by ID for the given business.
func (s *service) Delete(id, businessID uuid.UUID) error {
	if err := s.repo.Delete(id, businessID); err != nil {
		return err
	}
	return nil
}

// LookupByBarcode resolves the exact barcode value used by a scanner.
func (s *service) LookupByBarcode(businessID uuid.UUID, code string) (*Product, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, ErrBarcodeNotFound
	}
	return s.repo.FindByBarcode(businessID, code)
}
