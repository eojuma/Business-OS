package products

import (
	"errors"
	"net/http"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

type createRequest struct {
	Name             string  `json:"name" binding:"required"`
	Category         string  `json:"category"`
	Unit             string  `json:"unit" binding:"required"`
	Price            int64   `json:"price" binding:"required"` // cents
	SKU              string  `json:"sku"`
	Barcode          string  `json:"barcode"`
	SupplierID       *string `json:"supplier_id"`
	ReorderPoint     *int64  `json:"reorder_point"`
	ReorderQuantity  *int64  `json:"reorder_quantity"`
	TaxRateID        *string `json:"tax_rate_id"`
	PriceIncludesTax bool    `json:"price_includes_tax"`
}

func parseSupplierID(raw *string) (*uuid.UUID, error) {
	return parseOptionalUUID(raw)
}

func parseOptionalUUID(raw *string) (*uuid.UUID, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(*raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func (h *Handler) Create(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	var req createRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	supplierID, err := parseSupplierID(req.SupplierID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid supplier_id")
		return
	}
	taxRateID, err := parseOptionalUUID(req.TaxRateID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid tax_rate_id")
		return
	}

	p, err := h.service.Create(CreateInput{
		BusinessID:       businessID,
		Name:             req.Name,
		Category:         req.Category,
		Unit:             req.Unit,
		Price:            req.Price,
		SKU:              req.SKU,
		Barcode:          req.Barcode,
		SupplierID:       supplierID,
		ReorderPoint:     req.ReorderPoint,
		ReorderQuantity:  req.ReorderQuantity,
		TaxRateID:        taxRateID,
		PriceIncludesTax: req.PriceIncludesTax,
	})
	if err != nil {
		if errors.Is(err, ErrInvalidPrice) || errors.Is(err, ErrSupplierNotFound) || errors.Is(err, ErrInvalidReorderSetup) || errors.Is(err, ErrTaxRateNotFound) || errors.Is(err, ErrDuplicateBarcode) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to create product")
		return
	}

	response.Success(c, http.StatusCreated, p)
}

func (h *Handler) List(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	products, err := h.service.List(businessID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to list products")
		return
	}

	response.Success(c, http.StatusOK, products)
}

func (h *Handler) Get(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product id")
		return
	}

	p, err := h.service.Get(id, businessID)
	if err != nil {
		if errors.Is(err, ErrProductNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to fetch product")
		return
	}

	response.Success(c, http.StatusOK, p)
}

type updateRequest struct {
	Name             *string `json:"name"`
	Category         *string `json:"category"`
	Unit             *string `json:"unit"`
	Price            *int64  `json:"price"`
	SKU              *string `json:"sku"`
	Barcode          *string `json:"barcode"`
	SupplierID       *string `json:"supplier_id"`
	ReorderPoint     *int64  `json:"reorder_point"`
	ReorderQuantity  *int64  `json:"reorder_quantity"`
	TaxRateID        *string `json:"tax_rate_id"`
	PriceIncludesTax *bool   `json:"price_includes_tax"`
}

func (h *Handler) Update(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product id")
		return
	}

	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	supplierID, err := parseSupplierID(req.SupplierID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid supplier_id")
		return
	}
	taxRateID, err := parseOptionalUUID(req.TaxRateID)
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid tax_rate_id")
		return
	}
	clearTaxRate := req.TaxRateID != nil && *req.TaxRateID == ""

	p, err := h.service.Update(id, businessID, UpdateInput{
		Name:             req.Name,
		Category:         req.Category,
		Unit:             req.Unit,
		Price:            req.Price,
		SKU:              req.SKU,
		Barcode:          req.Barcode,
		SupplierID:       supplierID,
		ReorderPoint:     req.ReorderPoint,
		ReorderQuantity:  req.ReorderQuantity,
		TaxRateID:        taxRateID,
		PriceIncludesTax: req.PriceIncludesTax,
		ClearTaxRate:     clearTaxRate,
	})
	if err != nil {
		if errors.Is(err, ErrProductNotFound) {
			response.Error(c, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, ErrInvalidPrice) || errors.Is(err, ErrSupplierNotFound) || errors.Is(err, ErrInvalidReorderSetup) || errors.Is(err, ErrTaxRateNotFound) || errors.Is(err, ErrDuplicateBarcode) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to update product")
		return
	}

	response.Success(c, http.StatusOK, p)
}

func (h *Handler) Delete(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid product id")
		return
	}

	if err := h.service.Delete(id, businessID); err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to delete product")
		return
	}

	response.Success(c, http.StatusOK, gin.H{"deleted": true})
}

// LookupByBarcode resolves a scanner value to one product.
func (h *Handler) LookupByBarcode(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}
	code := c.Query("code")
	if code == "" {
		response.Error(c, http.StatusBadRequest, "code is required")
		return
	}
	p, err := h.service.LookupByBarcode(businessID, code)
	if errors.Is(err, ErrBarcodeNotFound) {
		response.Error(c, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "failed to look up barcode")
		return
	}
	response.Success(c, http.StatusOK, p)
}
