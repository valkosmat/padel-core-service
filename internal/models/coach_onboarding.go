package models

import "time"

const (
	ApplicationStatusPending   = "PENDING"
	ApplicationStatusApproved  = "APPROVED"
	ApplicationStatusRejected  = "REJECTED"
	ApplicationStatusWithdrawn = "WITHDRAWN"
	ApplicationStatusAccepted  = "ACCEPTED"

	UserStatusActive    = "ACTIVE"
	UserStatusSuspended = "SUSPENDED"
)

type CoachApplication struct {
	ID              int64      `json:"id"`
	FirstName       string     `json:"first_name"`
	LastName        string     `json:"last_name"`
	Email           string     `json:"email"`
	Phone           string     `json:"phone"`
	City            string     `json:"city"`
	ExperienceYears int        `json:"experience_years"`
	Bio             string     `json:"bio"`
	Motivation      string     `json:"motivation"`
	Specialties     []string   `json:"specialties"`
	Languages       []string   `json:"languages"`
	Timezone        string     `json:"timezone"`
	HourlyRate      float64    `json:"hourly_rate"`
	Status          string     `json:"status"`
	PublicTokenHash string     `json:"-"`
	ReapplyCount    int        `json:"reapply_count"`
	AdminNote       string     `json:"admin_note,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
	ConsentVersion  string     `json:"consent_version"`
	ConsentAt       time.Time  `json:"consent_at"`
	ReviewedBy      *int       `json:"reviewed_by,omitempty"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	InviteSentAt    *time.Time `json:"invite_sent_at,omitempty"`
	AcceptedAt      *time.Time `json:"accepted_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type CreateCoachApplicationDTO struct {
	FirstName       string   `json:"first_name" binding:"required,max=100"`
	LastName        string   `json:"last_name" binding:"required,max=100"`
	Email           string   `json:"email" binding:"required,email,max=255"`
	Phone           string   `json:"phone" binding:"max=50"`
	City            string   `json:"city" binding:"max=100"`
	ExperienceYears int      `json:"experience_years" binding:"gte=0,lte=80"`
	Bio             string   `json:"bio" binding:"required,max=5000"`
	Motivation      string   `json:"motivation" binding:"max=5000"`
	Specialties     []string `json:"specialties" binding:"max=20,dive,max=50"`
	Languages       []string `json:"languages" binding:"max=20,dive,max=50"`
	Timezone        string   `json:"timezone" binding:"max=64"`
	HourlyRate      float64  `json:"hourly_rate" binding:"gte=0,lte=100000"`
	Consent         bool     `json:"consent"`
}

type CoachApplicationCreated struct {
	Token  string `json:"token"`
	Status string `json:"status"`
}

type CoachApplicationPublic struct {
	ID              int64            `json:"id"`
	FirstName       string           `json:"first_name"`
	LastName        string           `json:"last_name"`
	Email           string           `json:"email"`
	Phone           string           `json:"phone"`
	City            string           `json:"city"`
	ExperienceYears int              `json:"experience_years"`
	Bio             string           `json:"bio"`
	Motivation      string           `json:"motivation"`
	Specialties     []string         `json:"specialties"`
	Languages       []string         `json:"languages"`
	Timezone        string           `json:"timezone"`
	HourlyRate      float64          `json:"hourly_rate"`
	Status          string           `json:"status"`
	RejectionReason string           `json:"rejection_reason,omitempty"`
	InviteEmail     string           `json:"invite_email,omitempty"`
	InviteExpiresAt *time.Time       `json:"invite_expires_at,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	ReviewedAt      *time.Time       `json:"reviewed_at,omitempty"`
	AcceptedAt      *time.Time       `json:"accepted_at,omitempty"`
	Documents       []*CoachDocument `json:"documents"`
}

type CoachDocument struct {
	ID          int64      `json:"id"`
	S3Key       string     `json:"-"`
	FileName    string     `json:"file_name"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	ConfirmedAt *time.Time `json:"confirmed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type PresignDocumentDTO struct {
	FileName    string `json:"file_name" binding:"required,max=255"`
	ContentType string `json:"content_type" binding:"required,max=100"`
	SizeBytes   int64  `json:"size_bytes" binding:"required,gt=0"`
}

type PresignDocumentResponse struct {
	DocumentID int64  `json:"document_id"`
	UploadURL  string `json:"upload_url"`
	Key        string `json:"key"`
	ExpiresIn  int    `json:"expires_in"`
}

type ConfirmDocumentDTO struct {
	DocumentID int64 `json:"document_id" binding:"required"`
}

type CoachInvite struct {
	ID            int64      `json:"id"`
	ApplicationID int64      `json:"application_id"`
	Email         string     `json:"email"`
	URL           string     `json:"url,omitempty"`
	ExpiresAt     time.Time  `json:"expires_at"`
	UsedAt        *time.Time `json:"used_at,omitempty"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type AcceptInviteDTO struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required,min=6,max=72"`
}

type ApproveApplicationDTO struct {
	AccountEmail string `json:"account_email" binding:"omitempty,email,max=255"`
}

type RejectApplicationDTO struct {
	Reason string `json:"reason" binding:"required,max=2000"`
}

type UpdateApplicationDTO struct {
	AdminNote *string `json:"admin_note" binding:"omitempty,max=5000"`
}

type AdminApplicationFilters struct {
	Status string
	Search string
	Limit  int
	Offset int
}

type AdminApplicationDetail struct {
	Application *CoachApplication   `json:"application"`
	Documents   []*CoachDocument    `json:"documents"`
	Events      []*ApplicationEvent `json:"events"`
	Invite      *CoachInvite        `json:"invite,omitempty"`
}

type ApplicationEvent struct {
	ID        int64                  `json:"id"`
	EventType string                 `json:"event_type"`
	ActorType string                 `json:"actor_type"`
	ActorID   *int                   `json:"actor_id,omitempty"`
	Payload   map[string]interface{} `json:"payload,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
}

type AdminCoachListItem struct {
	UserID      int       `json:"user_id"`
	Email       string    `json:"email"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	Status      string    `json:"status"`
	HourlyRate  float64   `json:"hourly_rate"`
	Specialties []string  `json:"specialties"`
	CreatedAt   time.Time `json:"created_at"`
}

type UpdateCoachStatusDTO struct {
	Status string `json:"status" binding:"required,oneof=ACTIVE SUSPENDED"`
}

type OutboxEmail struct {
	ID       int64
	ToEmail  string
	Subject  string
	Body     string
	Attempts int
}
