package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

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

func (h *OrderHandler) TestYooKassaWebhook(c *gin.Context) {
	var webhook models.PaymentWebhookDTO
	if err := c.ShouldBindJSON(&webhook); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook payload"})
		return
	}

	orderID := 0
	if webhook.Object.Metadata.OrderID != "" {
		fmt.Sscanf(webhook.Object.Metadata.OrderID, "%d", &orderID)
	}

	if orderID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order_id required"})
		return
	}

	switch webhook.Event {
	case "payment.succeeded":
		if err := h.service.HandlePaymentSuccess(c.Request.Context(), orderID, webhook.Object.ID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process payment"})
			return
		}
	case "payment.canceled":
		if err := h.service.HandlePaymentFailed(c.Request.Context(), orderID); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process payment"})
			return
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported event"})
		return
	}

	c.Status(http.StatusOK)
}

func (h *OrderHandler) GetCoachOrderDetail(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}

	detail, err := h.service.GetCoachOrderDetail(c.Request.Context(), userID, orderID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	c.JSON(http.StatusOK, detail)
}

func (h *OrderHandler) UpdateOrderStatusByCoach(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}

	var dto models.CoachUpdateOrderStatusDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	if err := h.service.UpdateOrderStatusByCoach(c.Request.Context(), userID, orderID, dto.Status); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update status"})
		return
	}

	c.Status(http.StatusOK)
}

func (h *OrderHandler) GetStudentOrderDetail(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}

	detail, err := h.service.GetStudentOrderDetail(c.Request.Context(), userID, orderID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	c.JSON(http.StatusOK, detail)
}

func (h *OrderHandler) UploadAnalysis(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}

	var dto models.CoachUploadAnalysisDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	if err := h.service.UploadAnalysis(c.Request.Context(), userID, orderID, dto); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to upload analysis"})
		return
	}

	c.Status(http.StatusOK)
}

func (h *OrderHandler) CreateClipComment(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}
	clipID, err := parseID64Param(c, "clipId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip ID"})
		return
	}

	var dto models.CreateClipCommentDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	comment, err := h.service.CreateClipComment(c.Request.Context(), userID, orderID, clipID, dto)
	if err != nil {
		respondClipCommentError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"comment": comment})
}

func (h *OrderHandler) GetCoachClipComments(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}
	clipID, err := parseID64Param(c, "clipId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip ID"})
		return
	}

	comments, err := h.service.GetCoachClipComments(c.Request.Context(), userID, orderID, clipID)
	if err != nil {
		respondClipCommentError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"comments": comments})
}

func (h *OrderHandler) GetStudentClipComments(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}
	clipID, err := parseID64Param(c, "clipId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip ID"})
		return
	}

	comments, err := h.service.GetStudentClipComments(c.Request.Context(), userID, orderID, clipID)
	if err != nil {
		respondClipCommentError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"comments": comments})
}

func (h *OrderHandler) UpdateClipComment(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}
	clipID, err := parseID64Param(c, "clipId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip ID"})
		return
	}
	commentID, err := parseID64Param(c, "commentId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid comment ID"})
		return
	}

	var dto models.UpdateClipCommentDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request", "details": err.Error()})
		return
	}

	if err := h.service.UpdateClipComment(c.Request.Context(), userID, orderID, clipID, commentID, dto); err != nil {
		respondClipCommentError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "comment updated"})
}

func (h *OrderHandler) DeleteClipComment(c *gin.Context) {
	userID := c.MustGet(middleware.UserIDKey).(int)
	orderID, err := parseIDParam(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order ID"})
		return
	}
	clipID, err := parseID64Param(c, "clipId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid clip ID"})
		return
	}
	commentID, err := parseID64Param(c, "commentId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid comment ID"})
		return
	}

	if err := h.service.DeleteClipComment(c.Request.Context(), userID, orderID, clipID, commentID); err != nil {
		respondClipCommentError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "comment deleted"})
}

func respondClipCommentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrOrderNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
	case errors.Is(err, service.ErrClipNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "clip not found"})
	case errors.Is(err, service.ErrClipCommentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "comment not found"})
	case errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, service.ErrEmptyComment):
		c.JSON(http.StatusBadRequest, gin.H{"error": "comment text is empty"})
	case errors.Is(err, service.ErrInvalidAnnotation):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid annotation payload"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process comment"})
	}
}

func parseID64Param(c *gin.Context, key string) (int64, error) {
	return strconv.ParseInt(c.Param(key), 10, 64)
}
