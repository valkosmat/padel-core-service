package models

import "time"

// User — сущность, полностью отражающая строку в БД
type User struct {
	ID           int       `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"` // "-" значит, что поле никогда не попадет в JSON ответ
	Role         string    `json:"role"`
	FirstName    string    `json:"first_name"`
	LastName     string    `json:"last_name"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CreateUserDTO — то, что мы ожидаем от фронтенда при регистрации
type CreateUserDTO struct {
	Email       string   `json:"email" binding:"required,email"`
	Password    string   `json:"password" binding:"required,min=6"`
	FirstName   string   `json:"first_name" binding:"required"`
	LastName    string   `json:"last_name" binding:"required"`
	IsCoach     bool     `json:"is_coach"`
	CoachBio    string   `json:"coach_bio"`
	HourlyRate  float64  `json:"hourly_rate"`
	Specialties []string `json:"specialties"`
	Languages   []string `json:"languages"`
	Timezone    string   `json:"timezone"`
	CalendarURL string   `json:"calendar_url"`
}

type AuthResponse struct {
	User  *User  `json:"user"`
	Token string `json:"token"`
}

type LoginDTO struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// CoachProfile — профиль тренера (1:1 с users)
type CoachProfile struct {
	UserID      int       `json:"user_id"`
	Bio         string    `json:"bio"`
	HourlyRate  float64   `json:"hourly_rate"`
	AvatarURL   string    `json:"avatar_url"`
	Specialties []string  `json:"specialties"`
	Languages   []string  `json:"languages"`
	Timezone    string    `json:"timezone"`
	CalendarURL string    `json:"calendar_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CoachProfileUpdateDTO — для PATCH /coach/profile
type CoachProfileUpdateDTO struct {
	Bio         *string   `json:"bio"`
	HourlyRate  *float64  `json:"hourly_rate"`
	AvatarURL   *string   `json:"avatar_url"`
	Specialties *[]string `json:"specialties"`
	Languages   *[]string `json:"languages"`
	Timezone    *string   `json:"timezone"`
	CalendarURL *string   `json:"calendar_url"`
}

// CoachPublicProfile — публичный профиль для каталога тренеров
type CoachPublicProfile struct {
	UserID      int      `json:"user_id"`
	FirstName   string   `json:"first_name"`
	LastName    string   `json:"last_name"`
	AvatarURL   string   `json:"avatar_url"`
	Bio         string   `json:"bio"`
	HourlyRate  float64  `json:"hourly_rate"`
	Specialties []string `json:"specialties"`
	Languages   []string `json:"languages"`
	Timezone    string   `json:"timezone"`
	CalendarURL string   `json:"calendar_url"`
}

// CoachListFilters — фильтры для списка тренеров
type CoachListFilters struct {
	Specialties []string
	Languages   []string
	MinRate     *float64
	MaxRate     *float64
	Search      string
	Limit       int
	Offset      int
}
