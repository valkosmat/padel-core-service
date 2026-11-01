package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"padel-core-service/internal/middleware"
	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/service"

	"github.com/gin-gonic/gin"
)

type CoachOnboardingHandler struct {
	service service.CoachOnboardingService
}

func NewCoachOnboardingHandler(s service.CoachOnboardingService) *CoachOnboardingHandler {
	return &CoachOnboardingHandler{service: s}
}

func (h *CoachOnboardingHandler) CreateApplication(c *gin.Context) {
	var dto models.CreateCoachApplicationDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	result, err := h.service.CreateApplication(c.Request.Context(), dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *CoachOnboardingHandler) GetApplication(c *gin.Context) {
	result, err := h.service.GetPublicApplication(c.Request.Context(), c.Param("token"))
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CoachOnboardingHandler) Withdraw(c *gin.Context) {
	if err := h.service.Withdraw(c.Request.Context(), c.Param("token")); err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": models.ApplicationStatusWithdrawn})
}

func (h *CoachOnboardingHandler) Reapply(c *gin.Context) {
	var dto models.CreateCoachApplicationDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	result, err := h.service.Reapply(c.Request.Context(), c.Param("token"), dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CoachOnboardingHandler) PresignDocument(c *gin.Context) {
	var dto models.PresignDocumentDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	result, err := h.service.PresignDocument(c.Request.Context(), c.Param("token"), dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *CoachOnboardingHandler) ConfirmDocument(c *gin.Context) {
	var dto models.ConfirmDocumentDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	doc, err := h.service.ConfirmDocument(c.Request.Context(), c.Param("token"), dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, doc)
}

func (h *CoachOnboardingHandler) AcceptInvite(c *gin.Context) {
	var dto models.AcceptInviteDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	result, err := h.service.AcceptInvite(c.Request.Context(), dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusCreated, result)
}

func (h *CoachOnboardingHandler) ListApplications(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	filters := models.AdminApplicationFilters{
		Status: strings.ToUpper(strings.TrimSpace(c.Query("status"))),
		Search: strings.TrimSpace(c.Query("search")),
		Limit:  limit,
		Offset: offset,
	}
	apps, total, err := h.service.ListApplications(c.Request.Context(), filters)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"applications": apps, "total": total, "limit": filters.Limit, "offset": filters.Offset})
}

func (h *CoachOnboardingHandler) GetApplicationDetail(c *gin.Context) {
	id, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	detail, err := h.service.GetApplicationDetail(c.Request.Context(), id)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *CoachOnboardingHandler) UpdateApplication(c *gin.Context) {
	id, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	var dto models.UpdateApplicationDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	if dto.AdminNote != nil {
		if err := h.service.UpdateAdminNote(c.Request.Context(), id, *dto.AdminNote); err != nil {
			respondOnboardingError(c, err)
			return
		}
	}
	detail, err := h.service.GetApplicationDetail(c.Request.Context(), id)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *CoachOnboardingHandler) Approve(c *gin.Context) {
	id, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	var dto models.ApproveApplicationDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	reviewerID := c.MustGet(middleware.UserIDKey).(int)
	invite, err := h.service.Approve(c.Request.Context(), id, reviewerID, dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": models.ApplicationStatusApproved, "invite": invite})
}

func (h *CoachOnboardingHandler) Reject(c *gin.Context) {
	id, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	var dto models.RejectApplicationDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	reviewerID := c.MustGet(middleware.UserIDKey).(int)
	if err := h.service.Reject(c.Request.Context(), id, reviewerID, dto.Reason); err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": models.ApplicationStatusRejected})
}

func (h *CoachOnboardingHandler) ResendInvite(c *gin.Context) {
	id, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	var dto models.ApproveApplicationDTO
	_ = c.ShouldBindJSON(&dto)
	reviewerID := c.MustGet(middleware.UserIDKey).(int)
	invite, err := h.service.ResendInvite(c.Request.Context(), id, reviewerID, dto)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"invite": invite})
}

func (h *CoachOnboardingHandler) RevokeInvite(c *gin.Context) {
	id, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	reviewerID := c.MustGet(middleware.UserIDKey).(int)
	if err := h.service.RevokeInvite(c.Request.Context(), id, reviewerID); err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "revoked"})
}

func (h *CoachOnboardingHandler) GetDocumentURL(c *gin.Context) {
	appID, err := parseID64Param(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid application id"})
		return
	}
	docID, err := parseID64Param(c, "docId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return
	}
	url, err := h.service.GetDocumentURL(c.Request.Context(), appID, docID)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": url, "expires_in": 900})
}

func (h *CoachOnboardingHandler) ListCoaches(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	coaches, err := h.service.ListCoaches(c.Request.Context(), strings.TrimSpace(c.Query("search")), limit, offset)
	if err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"coaches": coaches})
}

func (h *CoachOnboardingHandler) UpdateCoachStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid coach id"})
		return
	}
	var dto models.UpdateCoachStatusDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}
	if err := h.service.UpdateCoachStatus(c.Request.Context(), id, dto.Status); err != nil {
		respondOnboardingError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": dto.Status})
}

func respondOnboardingError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrApplicationNotFound),
		errors.Is(err, repository.ErrInviteNotFound),
		errors.Is(err, repository.ErrDocumentNotFound),
		errors.Is(err, repository.ErrCoachNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, service.ErrEmailTaken),
		errors.Is(err, repository.ErrEmailExists):
		c.JSON(http.StatusConflict, gin.H{"error": "email_taken", "message": "email already registered"})
	case errors.Is(err, repository.ErrApplicationPending):
		c.JSON(http.StatusConflict, gin.H{"error": "application_pending", "message": "application already pending"})
	case errors.Is(err, repository.ErrApplicationStatus),
		errors.Is(err, repository.ErrInviteUsed),
		errors.Is(err, repository.ErrInviteRevoked):
		c.JSON(http.StatusConflict, gin.H{"error": "invalid_status", "message": err.Error()})
	case errors.Is(err, repository.ErrInviteExpired):
		c.JSON(http.StatusGone, gin.H{"error": "invite_expired"})
	case errors.Is(err, service.ErrConsentRequired):
		c.JSON(http.StatusBadRequest, gin.H{"error": "consent_required"})
	case errors.Is(err, service.ErrDocumentLimit):
		c.JSON(http.StatusConflict, gin.H{"error": "document_limit"})
	case errors.Is(err, service.ErrDocumentType):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "document_type"})
	case errors.Is(err, service.ErrDocumentTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "document_too_large"})
	case errors.Is(err, service.ErrDocumentNotUploaded):
		c.JSON(http.StatusBadRequest, gin.H{"error": "document_not_uploaded"})
	default:
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
