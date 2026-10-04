package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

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
	// Coach Dashboard
	GetCoachOrderDetail(ctx context.Context, coachID, orderID int) (*models.CoachOrderDetail, error)
	UpdateOrderStatusByCoach(ctx context.Context, coachID, orderID int, status models.OrderStatus) error
	UploadAnalysis(ctx context.Context, coachID, orderID int, dto models.CoachUploadAnalysisDTO) error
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
	var paymentIDNull, paymentProviderNull sql.NullString
	err := r.db.QueryRowContext(ctx, query, paymentID).Scan(
		&order.ID,
		&order.StudentID,
		&order.CoachID,
		&order.VideoID,
		&order.Status,
		&order.Amount,
		&paymentIDNull,
		&paymentProviderNull,
		&order.CreatedAt,
		&order.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	if paymentIDNull.Valid {
		order.PaymentID = paymentIDNull.String
	}
	if paymentProviderNull.Valid {
		order.PaymentProvider = paymentProviderNull.String
	}
	return order, nil
}

func (r *orderRepo) GetCoachOrderDetail(ctx context.Context, coachID, orderID int) (*models.CoachOrderDetail, error) {
	whereClause := "WHERE o.id = $1"
	args := []interface{}{orderID}
	if coachID > 0 {
		whereClause += " AND o.coach_id = $2"
		args = append(args, coachID)
	}

	query := fmt.Sprintf(`
		SELECT 
			o.id, o.student_id, o.coach_id, o.video_id, o.status, o.amount,
			o.payment_id, o.payment_provider, o.analysis_text, o.analysis_video_s3_key,
			o.completed_at, o.created_at, o.updated_at,
			u.first_name, u.last_name, u.email,
			v.s3_key, v.duration_seconds
		FROM orders o
		JOIN users u ON u.id = o.student_id
		JOIN videos v ON v.id = o.video_id
		%s
	`, whereClause)

	detail := &models.CoachOrderDetail{Order: &models.Order{}}
	var paymentID, paymentProvider, analysisText, analysisVideoS3Key, completedAt sql.NullString
	var firstName, lastName, email, s3Key sql.NullString
	var durationSeconds sql.NullInt64

	var err error
	if coachID > 0 {
		err = r.db.QueryRowContext(ctx, query, orderID, coachID).Scan(
			&detail.ID, &detail.StudentID, &detail.CoachID, &detail.VideoID, &detail.Status, &detail.Amount,
			&paymentID, &paymentProvider, &analysisText, &analysisVideoS3Key,
			&completedAt, &detail.CreatedAt, &detail.UpdatedAt,
			&firstName, &lastName, &email,
			&s3Key, &durationSeconds,
		)
	} else {
		err = r.db.QueryRowContext(ctx, query, orderID).Scan(
			&detail.ID, &detail.StudentID, &detail.CoachID, &detail.VideoID, &detail.Status, &detail.Amount,
			&paymentID, &paymentProvider, &analysisText, &analysisVideoS3Key,
			&completedAt, &detail.CreatedAt, &detail.UpdatedAt,
			&firstName, &lastName, &email,
			&s3Key, &durationSeconds,
		)
	}
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	if paymentID.Valid {
		detail.PaymentID = paymentID.String
	}
	if paymentProvider.Valid {
		detail.PaymentProvider = paymentProvider.String
	}
	if analysisText.Valid {
		detail.AnalysisText = analysisText.String
	}
	if analysisVideoS3Key.Valid {
		detail.AnalysisVideoS3Key = analysisVideoS3Key.String
	}
	if completedAt.Valid {
		if t, err := time.Parse(time.RFC3339, completedAt.String); err == nil {
			detail.CompletedAt = &t
		}
	}
	if firstName.Valid && lastName.Valid {
		detail.StudentName = firstName.String + " " + lastName.String
	}
	if email.Valid {
		detail.StudentEmail = email.String
	}
	if s3Key.Valid {
		detail.VideoS3Key = s3Key.String
	}
	if durationSeconds.Valid {
		detail.VideoDuration = int(durationSeconds.Int64)
	}
	return detail, nil
}

func (r *orderRepo) UpdateOrderStatusByCoach(ctx context.Context, coachID, orderID int, status models.OrderStatus) error {
	query := `
		UPDATE orders
		SET status = $1, updated_at = NOW()
		WHERE id = $2 AND coach_id = $3
	`
	res, err := r.db.ExecContext(ctx, query, status, orderID, coachID)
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

func (r *orderRepo) UploadAnalysis(ctx context.Context, coachID, orderID int, dto models.CoachUploadAnalysisDTO) error {
	query := `
		UPDATE orders
		SET analysis_text = $1, analysis_video_s3_key = $2, status = 'COMPLETED', completed_at = NOW(), updated_at = NOW()
		WHERE id = $3 AND coach_id = $4
	`
	res, err := r.db.ExecContext(ctx, query, dto.AnalysisText, dto.AnalysisVideoS3Key, orderID, coachID)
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