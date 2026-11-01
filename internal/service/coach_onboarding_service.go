package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"padel-core-service/internal/auth"
	"padel-core-service/internal/email"
	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/storage"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrConsentRequired     = errors.New("consent is required")
	ErrDocumentLimit       = errors.New("document limit reached")
	ErrDocumentType        = errors.New("unsupported document type")
	ErrDocumentTooLarge    = errors.New("document is too large")
	ErrDocumentNotUploaded = errors.New("document was not uploaded")
	ErrEmailTaken          = errors.New("email already registered")
)

type CoachOnboardingService interface {
	CreateApplication(ctx context.Context, dto models.CreateCoachApplicationDTO) (*models.CoachApplicationCreated, error)
	GetPublicApplication(ctx context.Context, token string) (*models.CoachApplicationPublic, error)
	Withdraw(ctx context.Context, token string) error
	Reapply(ctx context.Context, token string, dto models.CreateCoachApplicationDTO) (*models.CoachApplicationCreated, error)
	PresignDocument(ctx context.Context, token string, dto models.PresignDocumentDTO) (*models.PresignDocumentResponse, error)
	ConfirmDocument(ctx context.Context, token string, dto models.ConfirmDocumentDTO) (*models.CoachDocument, error)
	AcceptInvite(ctx context.Context, dto models.AcceptInviteDTO) (*models.AuthResponse, error)

	ListApplications(ctx context.Context, filters models.AdminApplicationFilters) ([]*models.CoachApplication, int, error)
	GetApplicationDetail(ctx context.Context, id int64) (*models.AdminApplicationDetail, error)
	UpdateAdminNote(ctx context.Context, id int64, note string) error
	Approve(ctx context.Context, id int64, reviewerID int, dto models.ApproveApplicationDTO) (*models.CoachInvite, error)
	Reject(ctx context.Context, id int64, reviewerID int, reason string) error
	ResendInvite(ctx context.Context, id int64, reviewerID int, dto models.ApproveApplicationDTO) (*models.CoachInvite, error)
	RevokeInvite(ctx context.Context, id int64, reviewerID int) error
	GetDocumentURL(ctx context.Context, appID, documentID int64) (string, error)

	ListCoaches(ctx context.Context, search string, limit, offset int) ([]*models.AdminCoachListItem, error)
	UpdateCoachStatus(ctx context.Context, userID int, status string) error
}

type coachOnboardingService struct {
	repo           repository.CoachOnboardingRepository
	users          repository.UserRepository
	docs           storage.StorageService
	publicBaseURL  string
	inviteTTL      time.Duration
	consentVersion string
	maxFiles       int
	maxBytes       int64
}

func NewCoachOnboardingService(
	repo repository.CoachOnboardingRepository,
	users repository.UserRepository,
	docs storage.StorageService,
	publicBaseURL string,
	inviteTTLHours int,
	consentVersion string,
	maxFiles int,
	maxBytes int64,
) CoachOnboardingService {
	if inviteTTLHours <= 0 {
		inviteTTLHours = 48
	}
	if maxFiles <= 0 {
		maxFiles = 5
	}
	if maxBytes <= 0 {
		maxBytes = 10 * 1024 * 1024
	}
	return &coachOnboardingService{
		repo:           repo,
		users:          users,
		docs:           docs,
		publicBaseURL:  strings.TrimRight(publicBaseURL, "/"),
		inviteTTL:      time.Duration(inviteTTLHours) * time.Hour,
		consentVersion: consentVersion,
		maxFiles:       maxFiles,
		maxBytes:       maxBytes,
	}
}

func (s *coachOnboardingService) CreateApplication(ctx context.Context, dto models.CreateCoachApplicationDTO) (*models.CoachApplicationCreated, error) {
	if !dto.Consent {
		return nil, ErrConsentRequired
	}
	existing, err := s.repo.FindPendingApplicationByEmail(ctx, dto.Email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, repository.ErrApplicationPending
	}

	rawToken, tokenHash, err := generateToken()
	if err != nil {
		return nil, err
	}
	app := &models.CoachApplication{
		FirstName:       strings.TrimSpace(dto.FirstName),
		LastName:        strings.TrimSpace(dto.LastName),
		Email:           normalizeEmail(dto.Email),
		Phone:           strings.TrimSpace(dto.Phone),
		City:            strings.TrimSpace(dto.City),
		ExperienceYears: dto.ExperienceYears,
		Bio:             strings.TrimSpace(dto.Bio),
		Motivation:      strings.TrimSpace(dto.Motivation),
		Specialties:     cleanList(dto.Specialties),
		Languages:       cleanList(dto.Languages),
		Timezone:        timezoneOrMoscow(dto.Timezone),
		HourlyRate:      dto.HourlyRate,
		Status:          models.ApplicationStatusPending,
		PublicTokenHash: tokenHash,
		ConsentVersion:  s.consentVersion,
		ConsentAt:       time.Now(),
	}
	if err := s.repo.CreateApplication(ctx, app); err != nil {
		return nil, err
	}
	if err := s.repo.AddEvent(ctx, app.ID, "SUBMITTED", "APPLICANT", nil, nil); err != nil {
		log.Printf("coach application %d: add event failed: %v", app.ID, err)
	}

	statusURL := fmt.Sprintf("%s/coach/application/%s", s.publicBaseURL, rawToken)
	subject, body := email.ApplicationReceived(app.FirstName, statusURL)
	_ = s.repo.EnqueueEmail(ctx, app.Email, subject, body)

	return &models.CoachApplicationCreated{Token: rawToken, Status: app.Status}, nil
}

func (s *coachOnboardingService) GetPublicApplication(ctx context.Context, token string) (*models.CoachApplicationPublic, error) {
	app, err := s.repo.FindApplicationByTokenHash(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	docs, err := s.repo.ListDocuments(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if docs == nil {
		docs = []*models.CoachDocument{}
	}
	public := &models.CoachApplicationPublic{
		ID:              app.ID,
		FirstName:       app.FirstName,
		LastName:        app.LastName,
		Email:           app.Email,
		Phone:           app.Phone,
		City:            app.City,
		ExperienceYears: app.ExperienceYears,
		Bio:             app.Bio,
		Motivation:      app.Motivation,
		Specialties:     app.Specialties,
		Languages:       app.Languages,
		Timezone:        app.Timezone,
		HourlyRate:      app.HourlyRate,
		Status:          app.Status,
		RejectionReason: app.RejectionReason,
		CreatedAt:       app.CreatedAt,
		ReviewedAt:      app.ReviewedAt,
		AcceptedAt:      app.AcceptedAt,
		Documents:       docs,
	}
	if invite, err := s.repo.FindLatestInvite(ctx, app.ID); err == nil && invite.UsedAt == nil && invite.RevokedAt == nil {
		public.InviteEmail = invite.Email
		public.InviteExpiresAt = &invite.ExpiresAt
	}
	return public, nil
}

func (s *coachOnboardingService) Withdraw(ctx context.Context, token string) error {
	app, err := s.repo.FindApplicationByTokenHash(ctx, hashToken(token))
	if err != nil {
		return err
	}
	if err := s.repo.Withdraw(ctx, app.ID); err != nil {
		return err
	}
	keys, err := s.repo.DeleteAllDocuments(ctx, app.ID)
	if err != nil {
		log.Printf("coach application %d: delete documents failed: %v", app.ID, err)
	}
	for _, key := range keys {
		if err := s.docs.DeleteObject(ctx, key); err != nil {
			log.Printf("coach application %d: delete object %s failed: %v", app.ID, key, err)
		}
	}
	return nil
}

func (s *coachOnboardingService) Reapply(ctx context.Context, token string, dto models.CreateCoachApplicationDTO) (*models.CoachApplicationCreated, error) {
	if !dto.Consent {
		return nil, ErrConsentRequired
	}
	app, err := s.repo.FindApplicationByTokenHash(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	dto.Email = normalizeEmail(dto.Email)
	updated, err := s.repo.Reapply(ctx, app.ID, dto, s.consentVersion)
	if err != nil {
		return nil, err
	}
	statusURL := fmt.Sprintf("%s/coach/application/%s", s.publicBaseURL, token)
	subject, body := email.ApplicationReceived(updated.FirstName, statusURL)
	_ = s.repo.EnqueueEmail(ctx, updated.Email, subject, body)
	return &models.CoachApplicationCreated{Token: token, Status: updated.Status}, nil
}

func (s *coachOnboardingService) PresignDocument(ctx context.Context, token string, dto models.PresignDocumentDTO) (*models.PresignDocumentResponse, error) {
	app, err := s.repo.FindApplicationByTokenHash(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	if app.Status != models.ApplicationStatusPending {
		return nil, repository.ErrApplicationStatus
	}
	count, err := s.repo.CountDocuments(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if count >= s.maxFiles {
		return nil, ErrDocumentLimit
	}
	if !allowedDocumentType(dto.ContentType) {
		return nil, ErrDocumentType
	}
	if dto.SizeBytes > s.maxBytes {
		return nil, ErrDocumentTooLarge
	}

	randomPart, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(dto.FileName))
	if len(ext) > 10 {
		ext = ""
	}
	key := fmt.Sprintf("applications/%d/%s%s", app.ID, randomPart, ext)
	doc, err := s.repo.CreateDocument(ctx, app.ID, key, dto.FileName, dto.ContentType, dto.SizeBytes)
	if err != nil {
		return nil, err
	}
	uploadURL, err := s.docs.GeneratePresignedURL(ctx, key, 15*time.Minute)
	if err != nil {
		return nil, err
	}
	return &models.PresignDocumentResponse{DocumentID: doc.ID, UploadURL: uploadURL, Key: key, ExpiresIn: 900}, nil
}

func (s *coachOnboardingService) ConfirmDocument(ctx context.Context, token string, dto models.ConfirmDocumentDTO) (*models.CoachDocument, error) {
	app, err := s.repo.FindApplicationByTokenHash(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	if app.Status != models.ApplicationStatusPending {
		return nil, repository.ErrApplicationStatus
	}
	doc, err := s.repo.GetDocument(ctx, app.ID, dto.DocumentID)
	if err != nil {
		return nil, err
	}
	if doc.ConfirmedAt != nil {
		return doc, nil
	}
	size, _, err := s.docs.HeadObject(ctx, doc.S3Key)
	if err != nil {
		return nil, ErrDocumentNotUploaded
	}
	if size > s.maxBytes {
		return nil, ErrDocumentTooLarge
	}
	return s.repo.ConfirmDocument(ctx, app.ID, dto.DocumentID)
}

func (s *coachOnboardingService) AcceptInvite(ctx context.Context, dto models.AcceptInviteDTO) (*models.AuthResponse, error) {
	invite, app, err := s.repo.FindInviteByTokenHash(ctx, hashToken(dto.Token))
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	user, err := s.repo.AcceptInvite(ctx, invite, app, string(hash))
	if err != nil {
		return nil, err
	}
	token, err := auth.GenerateToken(user.ID, user.Role)
	if err != nil {
		return nil, err
	}
	return &models.AuthResponse{User: user, Token: token}, nil
}

func (s *coachOnboardingService) ListApplications(ctx context.Context, filters models.AdminApplicationFilters) ([]*models.CoachApplication, int, error) {
	if filters.Limit <= 0 {
		filters.Limit = 20
	}
	if filters.Limit > 100 {
		filters.Limit = 100
	}
	if filters.Offset < 0 {
		filters.Offset = 0
	}
	return s.repo.ListAdminApplications(ctx, filters)
}

func (s *coachOnboardingService) GetApplicationDetail(ctx context.Context, id int64) (*models.AdminApplicationDetail, error) {
	app, err := s.repo.FindApplicationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	docs, err := s.repo.ListDocuments(ctx, id)
	if err != nil {
		return nil, err
	}
	if docs == nil {
		docs = []*models.CoachDocument{}
	}
	events, err := s.repo.ListEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	if events == nil {
		events = []*models.ApplicationEvent{}
	}
	detail := &models.AdminApplicationDetail{Application: app, Documents: docs, Events: events}
	if invite, err := s.repo.FindLatestInvite(ctx, id); err == nil {
		detail.Invite = invite
	}
	return detail, nil
}

func (s *coachOnboardingService) UpdateAdminNote(ctx context.Context, id int64, note string) error {
	return s.repo.UpdateAdminNote(ctx, id, note)
}

func (s *coachOnboardingService) Approve(ctx context.Context, id int64, reviewerID int, dto models.ApproveApplicationDTO) (*models.CoachInvite, error) {
	app, err := s.repo.FindApplicationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if app.Status != models.ApplicationStatusPending {
		return nil, repository.ErrApplicationStatus
	}
	accountEmail := strings.TrimSpace(dto.AccountEmail)
	if accountEmail == "" {
		accountEmail = app.Email
	}
	accountEmail = normalizeEmail(accountEmail)
	if err := s.ensureEmailFree(ctx, accountEmail); err != nil {
		return nil, err
	}

	rawToken, tokenHash, err := generateToken()
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(s.inviteTTL)
	invite, err := s.repo.Approve(ctx, id, reviewerID, accountEmail, tokenHash, expiresAt)
	if err != nil {
		return nil, err
	}
	invite.URL = s.inviteURL(rawToken)
	s.sendInviteEmail(ctx, app, accountEmail, rawToken, expiresAt)
	return invite, nil
}

func (s *coachOnboardingService) Reject(ctx context.Context, id int64, reviewerID int, reason string) error {
	app, err := s.repo.FindApplicationByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.Reject(ctx, id, reviewerID, reason); err != nil {
		return err
	}
	subject, body := email.ApplicationRejected(app.FirstName, reason)
	_ = s.repo.EnqueueEmail(ctx, app.Email, subject, body)
	return nil
}

func (s *coachOnboardingService) ResendInvite(ctx context.Context, id int64, reviewerID int, dto models.ApproveApplicationDTO) (*models.CoachInvite, error) {
	app, err := s.repo.FindApplicationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if app.Status != models.ApplicationStatusApproved {
		return nil, repository.ErrApplicationStatus
	}
	accountEmail := strings.TrimSpace(dto.AccountEmail)
	if accountEmail == "" {
		if latest, err := s.repo.FindLatestInvite(ctx, id); err == nil {
			accountEmail = latest.Email
		}
	}
	if accountEmail == "" {
		accountEmail = app.Email
	}
	accountEmail = normalizeEmail(accountEmail)
	if err := s.ensureEmailFree(ctx, accountEmail); err != nil {
		return nil, err
	}

	rawToken, tokenHash, err := generateToken()
	if err != nil {
		return nil, err
	}
	expiresAt := time.Now().Add(s.inviteTTL)
	invite, err := s.repo.ResendInvite(ctx, id, reviewerID, accountEmail, tokenHash, expiresAt)
	if err != nil {
		return nil, err
	}
	invite.URL = s.inviteURL(rawToken)
	s.sendInviteEmail(ctx, app, accountEmail, rawToken, expiresAt)
	return invite, nil
}

func (s *coachOnboardingService) RevokeInvite(ctx context.Context, id int64, reviewerID int) error {
	if err := s.repo.RevokeActiveInvite(ctx, id); err != nil {
		return err
	}
	return s.repo.AddEvent(ctx, id, "INVITE_REVOKED", "ADMIN", &reviewerID, nil)
}

func (s *coachOnboardingService) GetDocumentURL(ctx context.Context, appID, documentID int64) (string, error) {
	doc, err := s.repo.GetDocument(ctx, appID, documentID)
	if err != nil {
		return "", err
	}
	if doc.ConfirmedAt == nil {
		return "", ErrDocumentNotUploaded
	}
	return s.docs.GeneratePresignedGetURL(ctx, doc.S3Key, 15*time.Minute)
}

func (s *coachOnboardingService) ListCoaches(ctx context.Context, search string, limit, offset int) ([]*models.AdminCoachListItem, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.ListAdminCoaches(ctx, search, limit, offset)
}

func (s *coachOnboardingService) UpdateCoachStatus(ctx context.Context, userID int, status string) error {
	return s.repo.UpdateCoachStatus(ctx, userID, status)
}

func (s *coachOnboardingService) ensureEmailFree(ctx context.Context, email string) error {
	_, err := s.users.FindByEmail(ctx, email)
	if err == nil {
		return ErrEmailTaken
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

func (s *coachOnboardingService) inviteURL(rawToken string) string {
	return fmt.Sprintf("%s/accept-invite?token=%s", s.publicBaseURL, rawToken)
}

func (s *coachOnboardingService) sendInviteEmail(ctx context.Context, app *models.CoachApplication, to, rawToken string, expiresAt time.Time) {
	inviteURL := s.inviteURL(rawToken)
	subject, body := email.CoachInvite(app.FirstName, inviteURL, expiresAt.Format("02.01.2006 15:04 MST"))
	if err := s.repo.EnqueueEmail(ctx, to, subject, body); err != nil {
		log.Printf("coach application %d: enqueue invite email failed: %v", app.ID, err)
	}
}

func generateToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) (string, error) {
	raw := make([]byte, n)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func timezoneOrMoscow(tz string) string {
	if strings.TrimSpace(tz) == "" {
		return "Europe/Moscow"
	}
	return tz
}

func cleanList(items []string) []string {
	result := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" || seen[strings.ToLower(item)] {
			continue
		}
		seen[strings.ToLower(item)] = true
		result = append(result, item)
	}
	return result
}

func allowedDocumentType(contentType string) bool {
	switch strings.ToLower(contentType) {
	case "application/pdf", "image/jpeg", "image/png":
		return true
	}
	return false
}
