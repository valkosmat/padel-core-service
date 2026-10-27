package models

import (
	"encoding/json"
	"time"
)

type ClipComment struct {
	ID          int64           `json:"id"`
	ClipID      int64           `json:"clip_id"`
	CoachID     int             `json:"coach_id"`
	TimeSeconds int             `json:"time_seconds"`
	Text        string          `json:"text"`
	Type        string          `json:"type"`
	Payload     json.RawMessage `json:"payload,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	CoachName   string          `json:"coach_name,omitempty"`
}

type CreateClipCommentDTO struct {
	Text        string          `json:"text"`
	TimeSeconds int             `json:"time_seconds"`
	Type        string          `json:"type"`
	Payload     json.RawMessage `json:"payload"`
}

type UpdateClipCommentDTO struct {
	Text string `json:"text" binding:"required"`
}

// AnnotationPayload — разметка поверх стоп-кадра клипа.
// Все координаты нормализованы в диапазоне 0..1 относительно кадра.
type AnnotationPayload struct {
	Items []AnnotationItem `json:"items"`
}

type AnnotationItem struct {
	Tool   string      `json:"tool"`
	Color  string      `json:"color"`
	Width  float64     `json:"width"`
	From   []float64   `json:"from,omitempty"`
	To     []float64   `json:"to,omitempty"`
	Points [][]float64 `json:"points,omitempty"`
	At     []float64   `json:"at,omitempty"`
	Text   string      `json:"text,omitempty"`
	Size   float64     `json:"size,omitempty"`
}
