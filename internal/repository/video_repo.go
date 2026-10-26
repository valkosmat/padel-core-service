package repository

import (
	"context"
	"database/sql"
	"padel-core-service/internal/models"
)

type VideoRepository interface {
	Create(ctx context.Context, video *models.Video) error
	UpdateStatus(ctx context.Context, id int, ownerID int, status string) error
	FindByID(ctx context.Context, id int) (*models.Video, error)
	FindByOwner(ctx context.Context, ownerID int) ([]*models.Video, error)
	FindClipsByVideoID(ctx context.Context, videoID int) ([]*models.VideoClip, error)
	FindClipByID(ctx context.Context, id int) (*models.VideoClip, error)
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

func (r *videoRepo) FindByID(ctx context.Context, id int) (*models.Video, error) {
	query := `
		SELECT id, owner_id, s3_key, status, duration_seconds, created_at 
		FROM videos 
		WHERE id = $1
	`
	video := &models.Video{}

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&video.ID,
		&video.OwnerID,
		&video.S3Key,
		&video.Status,
		// Если в БД duration_seconds может быть NULL, используйте coalesce(duration_seconds, 0) в запросе
		// или sql.NullInt64 при сканировании. Для простоты MVP используем прямое сканирование:
		&video.DurationSeconds,
		&video.CreatedAt,
	)

	if err != nil {
		return nil, err // Если видео не найдено, вернется sql.ErrNoRows
	}

	return video, nil
}

func (r *videoRepo) FindByOwner(ctx context.Context, ownerID int) ([]*models.Video, error) {
	query := `
		SELECT id, owner_id, s3_key, status, duration_seconds, created_at 
		FROM videos 
		WHERE owner_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var videos []*models.Video
	for rows.Next() {
		video := &models.Video{}
		if err := rows.Scan(
			&video.ID,
			&video.OwnerID,
			&video.S3Key,
			&video.Status,
			&video.DurationSeconds,
			&video.CreatedAt,
		); err != nil {
			return nil, err
		}
		videos = append(videos, video)
	}
	return videos, rows.Err()
}

func (r *videoRepo) FindClipByID(ctx context.Context, id int) (*models.VideoClip, error) {
	query := `
		SELECT id, parent_video_id, s3_key, start_time_seconds, end_time_seconds, clip_type, created_at
		FROM video_clips
		WHERE id = $1
	`
	clip := &models.VideoClip{}
	var clipType sql.NullString
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&clip.ID,
		&clip.ParentVideoID,
		&clip.S3Key,
		&clip.StartTimeSeconds,
		&clip.EndTimeSeconds,
		&clipType,
		&clip.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if clipType.Valid {
		clip.ClipType = clipType.String
	}
	return clip, nil
}

func (r *videoRepo) FindClipsByVideoID(ctx context.Context, videoID int) ([]*models.VideoClip, error) {
	query := `
		SELECT id, parent_video_id, s3_key, start_time_seconds, end_time_seconds, clip_type, created_at
		FROM video_clips
		WHERE parent_video_id = $1
		ORDER BY start_time_seconds ASC
	`
	rows, err := r.db.QueryContext(ctx, query, videoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clips []*models.VideoClip
	for rows.Next() {
		clip := &models.VideoClip{}
		var clipType sql.NullString
		if err := rows.Scan(
			&clip.ID,
			&clip.ParentVideoID,
			&clip.S3Key,
			&clip.StartTimeSeconds,
			&clip.EndTimeSeconds,
			&clipType,
			&clip.CreatedAt,
		); err != nil {
			return nil, err
		}
		if clipType.Valid {
			clip.ClipType = clipType.String
		}
		clips = append(clips, clip)
	}
	return clips, rows.Err()
}
