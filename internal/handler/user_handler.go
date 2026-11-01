package handler

import (
	"errors"
	"net/http"
	"padel-core-service/internal/middleware"
	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/service"

	"github.com/gin-gonic/gin"
)

type UserHandler struct {
	service service.UserService
}

func NewUserHandler(s service.UserService) *UserHandler {
	return &UserHandler{service: s}
}

func (h *UserHandler) Register(c *gin.Context) {
	var req models.CreateUserDTO

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	// Теперь authData содержит и пользователя, и токен
	authData, err := h.service.RegisterUser(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, repository.ErrEmailExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
			return
		}
		// Записываем реальную причину в лог, клиенту отдаём общую ошибку
		c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create user"})
		return
	}

	c.JSON(http.StatusCreated, authData)
}

func (h *UserHandler) Login(c *gin.Context) {
	var req models.LoginDTO

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	authData, err := h.service.LoginUser(c.Request.Context(), req)
	if err != nil {
		// Для безопасности при неверном пароле отдаем 401 Unauthorized
		if err.Error() == "invalid email or password" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		if err.Error() == "account suspended" {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, authData)
}

func (h *UserHandler) GetMe(c *gin.Context) {
	// Достаем ID напрямую из контекста Gin, куда его положило Middleware
	// c.MustGet запаникует, если ключа нет, но Middleware гарантирует, что ключ там есть!
	userID := c.MustGet(middleware.UserIDKey).(int)

	user, err := h.service.GetUserProfile(c.Request.Context(), userID)
	if err != nil {
		if err.Error() == "user not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
		return
	}

	c.JSON(http.StatusOK, user)
}
