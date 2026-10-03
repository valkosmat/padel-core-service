package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"padel-core-service/internal/models"
)

type NotificationRepository interface {
	Create(ctx context.Context, n *models.Notification) error
	GetByUserID(ctx context.Context, userID int, limit, offset int) ([]*models.Notification, error)
	GetUnreadCount(ctx context.Context, userID int) (int, error)
	MarkAsRead(ctx context.Context, userID int, ids []int64) error
	MarkAllAsRead(ctx context.Context, userID int) error
}

type notificationRepo struct {
	db *sql.DB
}

func NewNotificationRepository(db *sql.DB) NotificationRepository {
	return &notificationRepo{db: db}
}

func (r *notificationRepo) Create(ctx context.Context, n *models.Notification) error {
	data, _ := json.Marshal(n.Data)
	query := `
		INSERT INTO notifications (user_id, type, title, message, data)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at
	`
	return r.db.QueryRowContext(ctx, query, n.UserID, n.Type, n.Title, n.Message, data).
		Scan(&n.ID, &n.CreatedAt)
}

func (r *notificationRepo) GetByUserID(ctx context.Context, userID int, limit, offset int) ([]*models.Notification, error) {
	query := `
		SELECT id, user_id, type, title, message, data, read_at, created_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.db.QueryContext(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notifications []*models.Notification
	for rows.Next() {
		n := &models.Notification{}
		var data []byte
		var readAt sql.NullTime
		if err := rows.Scan(
			&n.ID, &n.UserID, &n.Type, &n.Title, &n.Message, &data, &readAt, &n.CreatedAt,
		); err != nil {
			return nil, err
		}
		if readAt.Valid {
			n.ReadAt = &readAt.Time
		}
		if len(data) > 0 {
			_ = json.Unmarshal(data, &n.Data)
		}
		notifications = append(notifications, n)
	}
	return notifications, rows.Err()
}

func (r *notificationRepo) GetUnreadCount(ctx context.Context, userID int) (int, error) {
	query := `SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`
	var count int
	err := r.db.QueryRowContext(ctx, query, userID).Scan(&count)
	return count, err
}

func (r *notificationRepo) MarkAsRead(ctx context.Context, userID int, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids)+1)
	args[0] = userID
	for i, id := range ids {
		placeholders[i] = "$" + string(rune(i+2+'0'))
		args[i+1] = id
	}
	query := `UPDATE notifications SET read_at = NOW() WHERE user_id = $1 AND id IN (` + joinPlaceholders(placeholders) + `)`
	_, err := r.db.ExecContext(ctx, query, args...)
	return err
}

func (r *notificationRepo) MarkAllAsRead(ctx context.Context, userID int) error {
	query := `UPDATE notifications SET read_at = NOW() WHERE user_id = $1 AND read_at IS NULL`
	_, err := r.db.ExecContext(ctx, query, userID)
	return err
}

func joinPlaceholders(parts []string) string {
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += ","
		}
		result += p
	}
	return result
}