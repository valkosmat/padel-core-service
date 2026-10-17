package service

import (
	"context"
	"fmt"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
)

type NotificationService interface {
	Create(ctx context.Context, n *models.Notification) error
	GetUserNotifications(ctx context.Context, userID int, limit, offset int) (*models.NotificationListResponse, error)
	MarkAsRead(ctx context.Context, userID int, ids []int64) error
	MarkAllAsRead(ctx context.Context, userID int) error
	GetUnreadCount(ctx context.Context, userID int) (int, error)

	// Event triggers
	NotifyOrderCreated(ctx context.Context, orderID int, studentID, coachID int) error
	NotifyOrderPaid(ctx context.Context, orderID int, studentID, coachID int) error
	NotifyOrderProcessing(ctx context.Context, orderID int, coachID int) error
	NotifyOrderCompleted(ctx context.Context, orderID int, studentID int) error
}

type notificationService struct {
	repo repository.NotificationRepository
}

func NewNotificationService(repo repository.NotificationRepository) NotificationService {
	return &notificationService{repo: repo}
}

func (s *notificationService) Create(ctx context.Context, n *models.Notification) error {
	return s.repo.Create(ctx, n)
}

func (s *notificationService) GetUserNotifications(ctx context.Context, userID int, limit, offset int) (*models.NotificationListResponse, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	notifications, err := s.repo.GetByUserID(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	unreadCount, _ := s.repo.GetUnreadCount(ctx, userID)

	return &models.NotificationListResponse{
		Notifications: notifications,
		UnreadCount:   unreadCount,
	}, nil
}

func (s *notificationService) MarkAsRead(ctx context.Context, userID int, ids []int64) error {
	return s.repo.MarkAsRead(ctx, userID, ids)
}

func (s *notificationService) MarkAllAsRead(ctx context.Context, userID int) error {
	return s.repo.MarkAllAsRead(ctx, userID)
}

func (s *notificationService) GetUnreadCount(ctx context.Context, userID int) (int, error) {
	return s.repo.GetUnreadCount(ctx, userID)
}

func (s *notificationService) NotifyOrderCreated(ctx context.Context, orderID int, studentID, coachID int) error {
	// Notify student
	_ = s.Create(ctx, &models.Notification{
		UserID:  studentID,
		Type:    models.NotificationOrderCreated,
		Title:   "Заказ создан",
		Message: "Ваш заказ на разбор видео создан. Ожидает оплаты.",
		Data:    map[string]any{"order_id": orderID, "role": "student"},
	})
	// Notify coach
	_ = s.Create(ctx, &models.Notification{
		UserID:  coachID,
		Type:    models.NotificationOrderCreated,
		Title:   "Новый заказ",
		Message: "У вас новый заказ на разбор видео.",
		Data:    map[string]any{"order_id": orderID, "role": "coach"},
	})
	return nil
}

func (s *notificationService) NotifyOrderPaid(ctx context.Context, orderID int, studentID, coachID int) error {
	_ = s.Create(ctx, &models.Notification{
		UserID:  studentID,
		Type:    models.NotificationOrderPaid,
		Title:   "Оплата прошла успешно",
		Message: "Ваш заказ оплачен. Тренер приступит к разбору в ближайшее время.",
		Data:    map[string]any{"order_id": orderID},
	})
	_ = s.Create(ctx, &models.Notification{
		UserID:  coachID,
		Type:    models.NotificationOrderPaid,
		Title:   "Заказ оплачен",
		Message: "Студент оплатил заказ. Можно приступать к разбору.",
		Data:    map[string]any{"order_id": orderID},
	})
	return nil
}

func (s *notificationService) NotifyOrderProcessing(ctx context.Context, orderID int, studentID int) error {
	_ = s.Create(ctx, &models.Notification{
		UserID:  studentID,
		Type:    models.NotificationOrderProcessing,
		Title:   "Разбор в процессе",
		Message: "Тренер начал разбор вашего видео.",
		Data:    map[string]any{"order_id": orderID},
	})
	return nil
}

func (s *notificationService) NotifyOrderCompleted(ctx context.Context, orderID int, studentID int) error {
	_ = s.Create(ctx, &models.Notification{
		UserID:  studentID,
		Type:    models.NotificationOrderCompleted,
		Title:   "Разбор готов",
		Message: "Тренер завершил разбор вашего видео. Результаты доступны в заказе.",
		Data:    map[string]any{"order_id": orderID},
	})
	return nil
}

// Helper to format notifications with user names if needed
func formatOrderMessage(template string, args ...interface{}) string {
	return fmt.Sprintf(template, args...)
}
