package repository

import (
	"context"
	"database/sql"
	"padel-core-service/internal/models"
)

type VideoRepository interface {
	Create(ctx context.Context, video *models.Video) error
	UpdateStatus(ctx context.Context, id int, ownerID int, status string) error
}

type videoRepo struct {
	db *sql.DB
}

func NewVideoRepository(db *sql.DB) VideoRepository {
	return &videoRepo{db: db}
}

func (r *videoRepo) Create(ctx context.Context, video *models.Video) error {
	query := `
		INSERT INTO videos (owner_id, s3_key, status) 
		VALUES ($1, $2, $3) 
		RETURNING id, created_at
	`
	return r.db.QueryRowContext(ctx, query, video.OwnerID, video.S3Key, video.Status).
		Scan(&video.ID, &video.CreatedAt)
}

func (r *videoRepo) UpdateStatus(ctx context.Context, id int, ownerID int, status string) error {
	query := `UPDATE videos SET status = $1 WHERE id = $2 AND owner_id = $3`
	_, err := r.db.ExecContext(ctx, query, status, id, ownerID)
	return err
}
