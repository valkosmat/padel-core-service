package models

import "time"

type Video struct {
	ID              int       `json:"id"`
	OwnerID         int       `json:"owner_id"`
	S3Key           string    `json:"s3_key"`
	Status          string    `json:"status"` // PENDING, ANALYZING, COMPLETED
	DurationSeconds int       `json:"duration_seconds"`
	CreatedAt       time.Time `json:"created_at"`
}

type PresignedURLRequestDTO struct {
	FileName    string `json:"file_name" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
}

type PresignedURLResponseDTO struct {
	VideoID      int    `json:"video_id"`
	S3Key        string `json:"s3_key"`
	PresignedURL string `json:"presigned_url"`
}

type VideoClip struct {
	ID               int       `json:"id"`
	ParentVideoID    int       `json:"parent_video_id"`
	S3Key            string    `json:"s3_key"`
	StartTimeSeconds int       `json:"start_time_seconds"`
	EndTimeSeconds   int       `json:"end_time_seconds"`
	ClipType         string    `json:"clip_type"`
	CreatedAt        time.Time `json:"created_at"`
}
