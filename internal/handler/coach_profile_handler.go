package handler

import (
	"net/http"
	"strconv"
	"strings"

	"padel-core-service/internal/middleware"
	"padel-core-service/internal/models"
	"padel-core-service/internal/service"

	"github.com/gin-gonic/gin"
)

type CoachProfileHandler struct {
	service service.CoachProfileService
}

func NewCoachProfileHandler(s service.CoachProfileService) *CoachProfileHandler {
	return &CoachProfileHandler{service: s}
}

// GetMyProfile — GET /api/v1/coach/profile
func (h *CoachProfileHandler) GetMyProfile(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)

	profile, err := h.service.GetMyProfile(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coach profile not found"})
		return
	}

	c.JSON(http.StatusOK, profile)
}

// UpdateMyProfile — PATCH /api/v1/coach/profile
func (h *CoachProfileHandler) UpdateMyProfile(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)

	var dto models.CoachProfileUpdateDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	profile, err := h.service.UpdateMyProfile(c.Request.Context(), userID, dto)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update profile"})
		return
	}

	c.JSON(http.StatusOK, profile)
}

// GetPublicProfile — GET /api/v1/coaches/:id
func (h *CoachProfileHandler) GetPublicProfile(c *gin.Context) {
	userID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid coach ID"})
		return
	}

	profile, err := h.service.GetPublicProfile(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coach not found"})
		return
	}

	c.JSON(http.StatusOK, profile)
}

// ListCoaches — GET /api/v1/coaches
func (h *CoachProfileHandler) ListCoaches(c *gin.Context) {
	filters := models.CoachListFilters{
		Limit:  20,
		Offset: 0,
	}

	if l := c.Query("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 {
			filters.Limit = v
		}
	}
	if o := c.Query("offset"); o != "" {
		if v, err := strconv.Atoi(o); err == nil && v >= 0 {
			filters.Offset = v
		}
	}

	if s := c.Query("search"); s != "" {
		filters.Search = s
	}

	if spec := c.Query("specialties"); spec != "" {
		filters.Specialties = strings.Split(spec, ",")
		for i := range filters.Specialties {
			filters.Specialties[i] = strings.TrimSpace(filters.Specialties[i])
		}
	}

	if lang := c.Query("languages"); lang != "" {
		filters.Languages = strings.Split(lang, ",")
		for i := range filters.Languages {
			filters.Languages[i] = strings.TrimSpace(filters.Languages[i])
		}
	}

	if minRate := c.Query("min_rate"); minRate != "" {
		if v, err := strconv.ParseFloat(minRate, 64); err == nil {
			filters.MinRate = &v
		}
	}

	if maxRate := c.Query("max_rate"); maxRate != "" {
		if v, err := strconv.ParseFloat(maxRate, 64); err == nil {
			filters.MaxRate = &v
		}
	}

	coaches, err := h.service.ListCoaches(c.Request.Context(), filters)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list coaches"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"coaches": coaches})
}

func parseIDParam(c *gin.Context, key string) (int, error) {
	str := c.Param(key)
	if str == "" {
		return 0, nil
	}
	return strconv.Atoi(str)
}