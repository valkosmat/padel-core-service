package handler

import (
	"net/http"
	"strconv"

	"padel-core-service/internal/middleware"
	"padel-core-service/internal/models"
	"padel-core-service/internal/service"

	"github.com/gin-gonic/gin"
)

type VideoHandler struct {
	service service.VideoService
}

func NewVideoHandler(s service.VideoService) *VideoHandler {
	return &VideoHandler{service: s}
}

// GetPresignedURL — POST /api/v1/videos/presigned-url
func (h *VideoHandler) GetPresignedURL(c *gin.Context) {
	var req models.PresignedURLRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	// Достаем ID пользователя из контекста (гарантированно есть благодаря Middleware)
	userID := c.MustGet(middleware.UserIDKey).(int)

	response, err := h.service.InitUpload(c.Request.Context(), userID, req.FileName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize upload"})
		return
	}

	c.JSON(http.StatusOK, response)
}

// ConfirmUpload — POST /api/v1/videos/:id/complete
func (h *VideoHandler) ConfirmUpload(c *gin.Context) {
	// Достаем ID видео из URL параметра (/:id/complete)
	videoIDStr := c.Param("id")
	videoID, err := strconv.Atoi(videoIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid video ID"})
		return
	}

	userID := c.MustGet(middleware.UserIDKey).(int)

	if err := h.service.ConfirmUpload(c.Request.Context(), userID, videoID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to confirm upload"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Upload confirmed, waiting for payment to start analysis",
		"status":  "PENDING",
	})
}

// ListVideos — GET /api/v1/videos
func (h *VideoHandler) ListVideos(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)

	videos, err := h.service.ListUserVideos(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list videos"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"videos": videos})
}

// GetClips — GET /api/v1/videos/:id/clips
func (h *VideoHandler) GetClips(c *gin.Context) {
	videoIDStr := c.Param("id")
	videoID, err := strconv.Atoi(videoIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid video ID"})
		return
	}

	userID := c.MustGet(middleware.UserIDKey).(int)

	clips, err := h.service.GetVideoClips(c.Request.Context(), userID, videoID)
	if err != nil {
		if err.Error() == "video not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "video not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get clips"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"clips": clips})
}
