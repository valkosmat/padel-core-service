package handler

import (
	"encoding/json"
	"fmt"
	"net/http"

	"padel-core-service/internal/middleware"
	"padel-core-service/internal/models"
	"padel-core-service/internal/service"

	"github.com/gin-gonic/gin"
)

type OrderHandler struct {
	service service.OrderService
}

func NewOrderHandler(s service.OrderService) *OrderHandler {
	return &OrderHandler{service: s}
}

func (h *OrderHandler) CreateOrder(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)

	var dto models.CreateOrderDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	resp, err := h.service.CreateOrder(c.Request.Context(), userID, dto)
	if err != nil {
		switch err {
		case service.ErrVideoNotOwned:
			c.JSON(http.StatusForbidden, gin.H{"error": "video not owned by user"})
		case service.ErrVideoNotReady:
			c.JSON(http.StatusBadRequest, gin.H{"error": "video not ready for analysis"})
		case service.ErrCoachNotFound:
			c.JSON(http.StatusNotFound, gin.H{"error": "coach not found"})
		case service.ErrInvalidAmount:
			c.JSON(http.StatusBadRequest, gin.H{"error": "coach has no hourly rate set"})
		case service.ErrOrderExists:
			c.JSON(http.StatusConflict, gin.H{"error": "order already exists for this video and coach"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create order"})
		}
		return
	}

	c.JSON(http.StatusCreated, resp)
}

func (h *OrderHandler) GetOrder(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}

	order, err := h.service.GetOrder(c.Request.Context(), orderID, userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	c.JSON(http.StatusOK, order)
}

func (h *OrderHandler) GetMyOrders(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)

	orders, err := h.service.GetMyOrders(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get orders"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

func (h *OrderHandler) GetCoachOrders(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)

	orders, err := h.service.GetCoachOrders(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get orders"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

func (h *OrderHandler) YooKassaWebhook(c *gin.Context) {
	var webhook models.PaymentWebhookDTO
	body, _ := c.GetRawData()

	if err := json.Unmarshal(body, &webhook); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook payload"})
		return
	}

	orderID := 0
	if webhook.Object.Metadata.OrderID != "" {
		fmt.Sscanf(webhook.Object.Metadata.OrderID, "%d", &orderID)
	}

	switch webhook.Event {
	case "payment.succeeded":
		if orderID > 0 {
			h.service.HandlePaymentSuccess(c.Request.Context(), orderID, webhook.Object.ID)
		}
	case "payment.canceled":
		if orderID > 0 {
			h.service.HandlePaymentFailed(c.Request.Context(), orderID)
		}
	}

	c.Status(http.StatusOK)
}