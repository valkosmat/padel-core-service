package models

import "time"

type ClipComment struct {
	ID          int64     `json:"id"`
	ClipID      int64     `json:"clip_id"`
	CoachID     int       `json:"coach_id"`
	TimeSeconds int       `json:"time_seconds"`
	Text        string    `json:"text"`
	Type        string    `json:"type"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	CoachName   string    `json:"coach_name,omitempty"`
}

type CreateClipCommentDTO struct {
	Text        string `json:"text" binding:"required"`
	TimeSeconds int    `json:"time_seconds"`
}

type UpdateClipCommentDTO struct {
	Text string `json:"text" binding:"required"`
}
