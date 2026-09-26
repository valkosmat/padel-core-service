package repository

import (
	"context"
	"database/sql"
	"errors"

	"padel-core-service/internal/models"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrOrderNotFound = errors.New("order not found")
	ErrVideoNotFound = errors.New("video not found")
)

type OrderRepository interface {
	Create(ctx context.Context, order *models.Order) error
	GetByID(ctx context.Context, id int) (*models.Order, error)
	GetByStudentID(ctx context.Context, studentID int) ([]*models.Order, error)
	GetByCoachID(ctx context.Context, coachID int) ([]*models.Order, error)
	UpdateStatus(ctx context.Context, id int, status models.OrderStatus, paymentID, paymentProvider string) error
	UpdateWebhookPayload(ctx context.Context, id int, payload []byte) error
	GetByPaymentID(ctx context.Context, paymentID string) (*models.Order, error)
}

type orderRepo struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) OrderRepository {
	return &orderRepo{db: db}
}

func (r *orderRepo) Create(ctx context.Context, order *models.Order) error {
	query := `
		INSERT INTO orders (student_id, coach_id, video_id, status, amount, payment_provider)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`
	err := r.db.QueryRowContext(ctx, query,
		order.StudentID,
		order.CoachID,
		order.VideoID,
		order.Status,
		order.Amount,
		order.PaymentProvider,
	).Scan(&order.ID, &order.CreatedAt, &order.UpdatedAt)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return ErrVideoNotFound
	}
	return err
}

func (r *orderRepo) GetByID(ctx context.Context, id int) (*models.Order, error) {
	query := `
		SELECT id, student_id, coach_id, video_id, status, amount, payment_id, payment_provider, created_at, updated_at
		FROM orders WHERE id = $1
	`
	order := &models.Order{}
	var paymentID, paymentProvider sql.NullString
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&order.ID,
		&order.StudentID,
		&order.CoachID,
		&order.VideoID,
		&order.Status,
		&order.Amount,
		&paymentID,
		&paymentProvider,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	if paymentID.Valid {
		order.PaymentID = paymentID.String
	}
	if paymentProvider.Valid {
		order.PaymentProvider = paymentProvider.String
	}
	return order, nil
}

func (r *orderRepo) GetByStudentID(ctx context.Context, studentID int) ([]*models.Order, error) {
	query := `
		SELECT id, student_id, coach_id, video_id, status, amount, payment_id, payment_provider, created_at, updated_at
		FROM orders WHERE student_id = $1 ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*models.Order
	for rows.Next() {
		o := &models.Order{}
		var paymentID, paymentProvider sql.NullString
		if err := rows.Scan(
			&o.ID, &o.StudentID, &o.CoachID, &o.VideoID, &o.Status,
			&o.Amount, &paymentID, &paymentProvider, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if paymentID.Valid {
			o.PaymentID = paymentID.String
		}
		if paymentProvider.Valid {
			o.PaymentProvider = paymentProvider.String
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (r *orderRepo) GetByCoachID(ctx context.Context, coachID int) ([]*models.Order, error) {
	query := `
		SELECT id, student_id, coach_id, video_id, status, amount, payment_id, payment_provider, created_at, updated_at
		FROM orders WHERE coach_id = $1 ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, coachID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*models.Order
	for rows.Next() {
		o := &models.Order{}
		var paymentID, paymentProvider sql.NullString
		if err := rows.Scan(
			&o.ID, &o.StudentID, &o.CoachID, &o.VideoID, &o.Status,
			&o.Amount, &paymentID, &paymentProvider, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if paymentID.Valid {
			o.PaymentID = paymentID.String
		}
		if paymentProvider.Valid {
			o.PaymentProvider = paymentProvider.String
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (r *orderRepo) UpdateStatus(ctx context.Context, id int, status models.OrderStatus, paymentID, paymentProvider string) error {
	query := `
		UPDATE orders
		SET status = $1, payment_id = $2, payment_provider = $3, updated_at = NOW()
		WHERE id = $4
	`
	res, err := r.db.ExecContext(ctx, query, status, paymentID, paymentProvider, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrOrderNotFound
	}
	return nil
}

func (r *orderRepo) UpdateWebhookPayload(ctx context.Context, id int, payload []byte) error {
	query := `
		UPDATE orders
		SET webhook_payload = $1, updated_at = NOW()
		WHERE id = $2
	`
	_, err := r.db.ExecContext(ctx, query, payload, id)
	return err
}

func (r *orderRepo) GetByPaymentID(ctx context.Context, paymentID string) (*models.Order, error) {
	query := `
		SELECT id, student_id, coach_id, video_id, status, amount, payment_id, payment_provider, created_at, updated_at
		FROM orders WHERE payment_id = $1
	`
	order := &models.Order{}
	err := r.db.QueryRowContext(ctx, query, paymentID).Scan(
		&order.ID,
		&order.StudentID,
		&order.CoachID,
		&order.VideoID,
		&order.Status,
		&order.Amount,
		&order.PaymentID,
		&order.PaymentProvider,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	return order, nil
}