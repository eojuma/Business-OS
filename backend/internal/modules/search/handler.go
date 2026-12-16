package search

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/businessos/backend/internal/shared/middleware"
	"github.com/businessos/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
)

// Handler serves the global search endpoint.
type Handler struct {
	service Service
}

// NewHandler creates a search handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// Search handles GET /api/v1/search.
func (h *Handler) Search(c *gin.Context) {
	businessID, err := middleware.CurrentBusinessID(c)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	limit := 0
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > MaxLimit {
			response.Error(c, http.StatusBadRequest, ErrInvalidLimit.Error())
			return
		}
		limit = parsed
	}

	query := strings.TrimSpace(c.Query("q"))
	if length := utf8.RuneCountInString(query); length < MinQueryLength || length > MaxQueryLength {
		response.Error(c, http.StatusBadRequest, ErrInvalidQuery.Error())
		return
	}

	role, _ := c.Get(middleware.ContextRoleKey)
	roleString, _ := role.(string)

	results, err := h.service.Search(c.Request.Context(), businessID, roleString, query, limit)
	if err != nil {
		if errors.Is(err, ErrInvalidQuery) || errors.Is(err, ErrInvalidLimit) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "failed to search")
		return
	}

	response.Success(c, http.StatusOK, gin.H{
		"query":   query,
		"results": results,
	})
}
