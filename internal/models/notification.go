package models

import "time"

type NotificationType string

const (
	NotificationOrderCreated       NotificationType = "order_created"
	NotificationOrderPaid          NotificationType = "order_paid"
	NotificationOrderProcessing    NotificationType = "order_processing"
	NotificationOrderCompleted     NotificationType = "order_completed"
	NotificationOrderCancelled     NotificationType = "order_cancelled"
	NotificationNewMessage         NotificationType = "new_message"
)

type Notification struct {
	ID        int64            `json:"id"`
	UserID    int              `json:"user_id"`
	Type      NotificationType `json:"type"`
	Title     string           `json:"title"`
	Message   string           `json:"message"`
	Data      map[string]any   `json:"data,omitempty"`
	ReadAt    *time.Time       `json:"read_at,omitempty"`
	CreatedAt time.Time        `json:"created_at"`
}

type NotificationListResponse struct {
	Notifications []*Notification `json:"notifications"`
	UnreadCount   int             `json:"unread_count"`
}

type MarkReadDTO struct {
	IDs []int64 `json:"ids" binding:"required"`
}