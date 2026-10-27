package repository

import (
	"context"
	"database/sql"
	"errors"

	"padel-core-service/internal/models"
)

var ErrClipCommentNotFound = errors.New("clip comment not found")

type ClipCommentRepository interface {
	CreateClipComment(ctx context.Context, comment *models.ClipComment) error
	GetCommentsByClipID(ctx context.Context, clipID int64) ([]*models.ClipComment, error)
	GetCommentByID(ctx context.Context, commentID int64) (*models.ClipComment, error)
	UpdateClipComment(ctx context.Context, commentID int64, coachID int, text string) error
	DeleteClipComment(ctx context.Context, commentID int64, coachID int) error
}

type clipCommentRepo struct {
	db *sql.DB
}

func NewClipCommentRepository(db *sql.DB) ClipCommentRepository {
	return &clipCommentRepo{db: db}
}

const clipCommentSelect = `
	SELECT c.id, c.clip_id, c.coach_id, c.time_seconds, c.text, c.type, c.payload,
	       c.created_at, c.updated_at, u.first_name, u.last_name
	FROM clip_comments c
	JOIN users u ON u.id = c.coach_id
`

func scanClipComment(scanner interface {
	Scan(dest ...interface{}) error
}) (*models.ClipComment, error) {
	comment := &models.ClipComment{}
	var firstName, lastName sql.NullString
	var payload []byte
	if err := scanner.Scan(
		&comment.ID,
		&comment.ClipID,
		&comment.CoachID,
		&comment.TimeSeconds,
		&comment.Text,
		&comment.Type,
		&payload,
		&comment.CreatedAt,
		&comment.UpdatedAt,
		&firstName,
		&lastName,
	); err != nil {
		return nil, err
	}
	if len(payload) > 0 {
		comment.Payload = payload
	}
	if firstName.Valid && lastName.Valid {
		comment.CoachName = firstName.String + " " + lastName.String
	} else if firstName.Valid {
		comment.CoachName = firstName.String
	} else if lastName.Valid {
		comment.CoachName = lastName.String
	}
	return comment, nil
}

func (r *clipCommentRepo) CreateClipComment(ctx context.Context, comment *models.ClipComment) error {
	query := `
		INSERT INTO clip_comments (clip_id, coach_id, time_seconds, text, type, payload)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at
	`
	var payload any
	if len(comment.Payload) > 0 {
		payload = string(comment.Payload)
	}
	return r.db.QueryRowContext(ctx, query,
		comment.ClipID,
		comment.CoachID,
		comment.TimeSeconds,
		comment.Text,
		comment.Type,
		payload,
	).Scan(&comment.ID, &comment.CreatedAt, &comment.UpdatedAt)
}

func (r *clipCommentRepo) GetCommentsByClipID(ctx context.Context, clipID int64) ([]*models.ClipComment, error) {
	query := clipCommentSelect + `
		WHERE c.clip_id = $1
		ORDER BY c.time_seconds ASC, c.created_at ASC, c.id ASC
	`
	rows, err := r.db.QueryContext(ctx, query, clipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comments []*models.ClipComment
	for rows.Next() {
		comment, err := scanClipComment(rows)
		if err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	return comments, rows.Err()
}

func (r *clipCommentRepo) GetCommentByID(ctx context.Context, commentID int64) (*models.ClipComment, error) {
	query := clipCommentSelect + ` WHERE c.id = $1`
	comment, err := scanClipComment(r.db.QueryRowContext(ctx, query, commentID))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrClipCommentNotFound
		}
		return nil, err
	}
	return comment, nil
}

func (r *clipCommentRepo) UpdateClipComment(ctx context.Context, commentID int64, coachID int, text string) error {
	query := `
		UPDATE clip_comments
		SET text = $1, updated_at = NOW()
		WHERE id = $2 AND coach_id = $3
	`
	res, err := r.db.ExecContext(ctx, query, text, commentID, coachID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrClipCommentNotFound
	}
	return nil
}

func (r *clipCommentRepo) DeleteClipComment(ctx context.Context, commentID int64, coachID int) error {
	query := `DELETE FROM clip_comments WHERE id = $1 AND coach_id = $2`
	res, err := r.db.ExecContext(ctx, query, commentID, coachID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrClipCommentNotFound
	}
	return nil
}
