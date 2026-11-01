package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"padel-core-service/internal/models"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrApplicationNotFound = errors.New("coach application not found")
	ErrApplicationPending  = errors.New("coach application already pending")
	ErrApplicationStatus   = errors.New("invalid coach application status")
	ErrInviteNotFound      = errors.New("coach invite not found")
	ErrInviteExpired       = errors.New("coach invite expired")
	ErrInviteUsed          = errors.New("coach invite already used")
	ErrInviteRevoked       = errors.New("coach invite revoked")
	ErrDocumentNotFound    = errors.New("coach document not found")
	ErrCoachNotFound       = errors.New("coach not found")
)

type CoachOnboardingRepository interface {
	CreateApplication(ctx context.Context, app *models.CoachApplication) error
	FindApplicationByTokenHash(ctx context.Context, tokenHash string) (*models.CoachApplication, error)
	FindApplicationByID(ctx context.Context, id int64) (*models.CoachApplication, error)
	FindPendingApplicationByEmail(ctx context.Context, email string) (*models.CoachApplication, error)
	Reapply(ctx context.Context, id int64, dto models.CreateCoachApplicationDTO, consentVersion string) (*models.CoachApplication, error)
	Withdraw(ctx context.Context, id int64) error
	UpdateAdminNote(ctx context.Context, id int64, note string) error
	Approve(ctx context.Context, id int64, reviewerID int, email, tokenHash string, expiresAt time.Time) (*models.CoachInvite, error)
	Reject(ctx context.Context, id int64, reviewerID int, reason string) error
	ResendInvite(ctx context.Context, id int64, reviewerID int, email, tokenHash string, expiresAt time.Time) (*models.CoachInvite, error)
	RevokeActiveInvite(ctx context.Context, applicationID int64) error
	FindLatestInvite(ctx context.Context, applicationID int64) (*models.CoachInvite, error)
	FindInviteByTokenHash(ctx context.Context, tokenHash string) (*models.CoachInvite, *models.CoachApplication, error)
	AcceptInvite(ctx context.Context, invite *models.CoachInvite, app *models.CoachApplication, passwordHash string) (*models.User, error)

	CreateDocument(ctx context.Context, appID int64, key, fileName, contentType string, size int64) (*models.CoachDocument, error)
	ConfirmDocument(ctx context.Context, appID, documentID int64) (*models.CoachDocument, error)
	GetDocument(ctx context.Context, appID, documentID int64) (*models.CoachDocument, error)
	ListDocuments(ctx context.Context, appID int64) ([]*models.CoachDocument, error)
	CountDocuments(ctx context.Context, appID int64) (int, error)
	DeleteAllDocuments(ctx context.Context, appID int64) ([]string, error)

	AddEvent(ctx context.Context, appID int64, eventType, actorType string, actorID *int, payload map[string]interface{}) error
	ListEvents(ctx context.Context, appID int64) ([]*models.ApplicationEvent, error)

	EnqueueEmail(ctx context.Context, to, subject, body string) error
	ClaimEmailBatch(ctx context.Context, limit int) ([]*models.OutboxEmail, error)
	MarkEmailSent(ctx context.Context, id int64) error
	MarkEmailFailed(ctx context.Context, id int64, sendErr string, maxAttempts int) error
	ResetStaleSending(ctx context.Context) error

	ListAdminApplications(ctx context.Context, filters models.AdminApplicationFilters) ([]*models.CoachApplication, int, error)
	ListAdminCoaches(ctx context.Context, search string, limit, offset int) ([]*models.AdminCoachListItem, error)
	UpdateCoachStatus(ctx context.Context, userID int, status string) error
}

type coachOnboardingRepo struct {
	db *sql.DB
}

func NewCoachOnboardingRepository(db *sql.DB) CoachOnboardingRepository {
	return &coachOnboardingRepo{db: db}
}

const applicationColumns = `
	id, first_name, last_name, email, phone, city, experience_years, bio, motivation,
	specialties::text, languages::text, timezone, hourly_rate, status, reapply_count,
	admin_note, rejection_reason, consent_version, consent_at, reviewed_by, reviewed_at,
	invite_sent_at, accepted_at, created_at, updated_at
`

func scanApplication(row interface{ Scan(...interface{}) error }) (*models.CoachApplication, error) {
	app := &models.CoachApplication{}
	var specialties, languages string
	var reviewedBy sql.NullInt64
	var reviewedAt, inviteSentAt, acceptedAt sql.NullTime
	err := row.Scan(
		&app.ID, &app.FirstName, &app.LastName, &app.Email, &app.Phone, &app.City,
		&app.ExperienceYears, &app.Bio, &app.Motivation, &specialties, &languages,
		&app.Timezone, &app.HourlyRate, &app.Status, &app.ReapplyCount, &app.AdminNote,
		&app.RejectionReason, &app.ConsentVersion, &app.ConsentAt, &reviewedBy, &reviewedAt,
		&inviteSentAt, &acceptedAt, &app.CreatedAt, &app.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if reviewedBy.Valid {
		v := int(reviewedBy.Int64)
		app.ReviewedBy = &v
	}
	if reviewedAt.Valid {
		app.ReviewedAt = &reviewedAt.Time
	}
	if inviteSentAt.Valid {
		app.InviteSentAt = &inviteSentAt.Time
	}
	if acceptedAt.Valid {
		app.AcceptedAt = &acceptedAt.Time
	}
	app.Specialties = parseArray(specialties)
	app.Languages = parseArray(languages)
	return app, nil
}

func (r *coachOnboardingRepo) CreateApplication(ctx context.Context, app *models.CoachApplication) error {
	query := `
		INSERT INTO coach_applications (
			first_name, last_name, email, phone, city, experience_years, bio, motivation,
			specialties, languages, timezone, hourly_rate, status, public_token_hash,
			reapply_count, consent_version, consent_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		RETURNING id, created_at, updated_at
	`
	err := r.db.QueryRowContext(ctx, query,
		app.FirstName, app.LastName, app.Email, app.Phone, app.City, app.ExperienceYears,
		app.Bio, app.Motivation, app.Specialties, app.Languages, app.Timezone, app.HourlyRate,
		app.Status, app.PublicTokenHash, app.ReapplyCount, app.ConsentVersion, app.ConsentAt,
	).Scan(&app.ID, &app.CreatedAt, &app.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "uq_coach_applications_pending_email" {
				return ErrApplicationPending
			}
			return ErrApplicationPending
		}
	}
	return err
}

func (r *coachOnboardingRepo) FindApplicationByTokenHash(ctx context.Context, tokenHash string) (*models.CoachApplication, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+applicationColumns+` FROM coach_applications WHERE public_token_hash = $1`, tokenHash)
	app, err := scanApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrApplicationNotFound
	}
	return app, err
}

func (r *coachOnboardingRepo) FindApplicationByID(ctx context.Context, id int64) (*models.CoachApplication, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+applicationColumns+` FROM coach_applications WHERE id = $1`, id)
	app, err := scanApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrApplicationNotFound
	}
	return app, err
}

func (r *coachOnboardingRepo) FindPendingApplicationByEmail(ctx context.Context, email string) (*models.CoachApplication, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+applicationColumns+` FROM coach_applications WHERE LOWER(email) = LOWER($1) AND status = 'PENDING' LIMIT 1`, email)
	app, err := scanApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return app, err
}

func (r *coachOnboardingRepo) Reapply(ctx context.Context, id int64, dto models.CreateCoachApplicationDTO, consentVersion string) (*models.CoachApplication, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	query := `
		UPDATE coach_applications SET
			first_name=$1, last_name=$2, email=$3, phone=$4, city=$5, experience_years=$6,
			bio=$7, motivation=$8, specialties=$9, languages=$10, timezone=$11, hourly_rate=$12,
			status='PENDING', rejection_reason='', admin_note='', reviewed_by=NULL, reviewed_at=NULL,
			invite_sent_at=NULL, accepted_at=NULL, consent_version=$13, consent_at=NOW(),
			reapply_count=reapply_count+1, updated_at=NOW()
		WHERE id=$14 AND status IN ('REJECTED','WITHDRAWN')
		RETURNING ` + applicationColumns
	row := tx.QueryRowContext(ctx, query,
		dto.FirstName, dto.LastName, normalizeEmail(dto.Email), dto.Phone, dto.City,
		dto.ExperienceYears, dto.Bio, dto.Motivation, dto.Specialties, dto.Languages,
		defaultTimezone(dto.Timezone), dto.HourlyRate, consentVersion, id,
	)
	app, err := scanApplication(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrApplicationStatus
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrApplicationPending
		}
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE coach_invites SET revoked_at=NOW() WHERE application_id=$1 AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return nil, err
	}
	if err := insertEventTx(ctx, tx, id, "REAPPLIED", "APPLICANT", nil, map[string]interface{}{"reapply_count": app.ReapplyCount}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return app, nil
}

func (r *coachOnboardingRepo) Withdraw(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE coach_applications SET status='WITHDRAWN', updated_at=NOW() WHERE id=$1 AND status IN ('PENDING','APPROVED')`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrApplicationStatus
	}
	if _, err := tx.ExecContext(ctx, `UPDATE coach_invites SET revoked_at=NOW() WHERE application_id=$1 AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, id, "WITHDRAWN", "APPLICANT", nil, nil); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *coachOnboardingRepo) UpdateAdminNote(ctx context.Context, id int64, note string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE coach_applications SET admin_note=$1, updated_at=NOW() WHERE id=$2`, note, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

func (r *coachOnboardingRepo) Approve(ctx context.Context, id int64, reviewerID int, email, tokenHash string, expiresAt time.Time) (*models.CoachInvite, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE coach_applications SET status='APPROVED', reviewed_by=$1, reviewed_at=NOW(),
			rejection_reason='', invite_sent_at=NOW(), updated_at=NOW()
		WHERE id=$2 AND status='PENDING'`, reviewerID, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrApplicationStatus
	}

	if _, err := tx.ExecContext(ctx, `UPDATE coach_invites SET revoked_at=NOW() WHERE application_id=$1 AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return nil, err
	}

	invite := &models.CoachInvite{ApplicationID: id, Email: normalizeEmail(email), ExpiresAt: expiresAt}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO coach_invites (application_id, email, token_hash, expires_at, created_by)
		VALUES ($1,$2,$3,$4,$5) RETURNING id, created_at`,
		id, invite.Email, tokenHash, expiresAt, reviewerID,
	).Scan(&invite.ID, &invite.CreatedAt)
	if err != nil {
		return nil, err
	}

	if err := insertEventTx(ctx, tx, id, "APPROVED", "ADMIN", &reviewerID, map[string]interface{}{"account_email": invite.Email}); err != nil {
		return nil, err
	}
	if err := insertEventTx(ctx, tx, id, "INVITE_SENT", "ADMIN", &reviewerID, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return invite, nil
}

func (r *coachOnboardingRepo) Reject(ctx context.Context, id int64, reviewerID int, reason string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `
		UPDATE coach_applications SET status='REJECTED', reviewed_by=$1, reviewed_at=NOW(),
			rejection_reason=$2, updated_at=NOW()
		WHERE id=$3 AND status='PENDING'`, reviewerID, reason, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrApplicationStatus
	}
	if _, err := tx.ExecContext(ctx, `UPDATE coach_invites SET revoked_at=NOW() WHERE application_id=$1 AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, id, "REJECTED", "ADMIN", &reviewerID, map[string]interface{}{"reason": reason}); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *coachOnboardingRepo) ResendInvite(ctx context.Context, id int64, reviewerID int, email, tokenHash string, expiresAt time.Time) (*models.CoachInvite, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM coach_applications WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrApplicationNotFound
		}
		return nil, err
	}
	if status != models.ApplicationStatusApproved {
		return nil, ErrApplicationStatus
	}

	if _, err := tx.ExecContext(ctx, `UPDATE coach_invites SET revoked_at=NOW() WHERE application_id=$1 AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return nil, err
	}

	invite := &models.CoachInvite{ApplicationID: id, Email: normalizeEmail(email), ExpiresAt: expiresAt}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO coach_invites (application_id, email, token_hash, expires_at, created_by)
		VALUES ($1,$2,$3,$4,$5) RETURNING id, created_at`,
		id, invite.Email, tokenHash, expiresAt, reviewerID,
	).Scan(&invite.ID, &invite.CreatedAt)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE coach_applications SET invite_sent_at=NOW(), updated_at=NOW() WHERE id=$1`, id); err != nil {
		return nil, err
	}
	if err := insertEventTx(ctx, tx, id, "INVITE_RESENT", "ADMIN", &reviewerID, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return invite, nil
}

func (r *coachOnboardingRepo) RevokeActiveInvite(ctx context.Context, applicationID int64) error {
	res, err := r.db.ExecContext(ctx, `UPDATE coach_invites SET revoked_at=NOW() WHERE application_id=$1 AND used_at IS NULL AND revoked_at IS NULL`, applicationID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrInviteNotFound
	}
	return nil
}

func (r *coachOnboardingRepo) FindLatestInvite(ctx context.Context, applicationID int64) (*models.CoachInvite, error) {
	invite := &models.CoachInvite{}
	var usedAt, revokedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT id, application_id, email, expires_at, used_at, revoked_at, created_at
		FROM coach_invites WHERE application_id=$1 ORDER BY created_at DESC LIMIT 1`, applicationID,
	).Scan(&invite.ID, &invite.ApplicationID, &invite.Email, &invite.ExpiresAt, &usedAt, &revokedAt, &invite.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInviteNotFound
	}
	if err != nil {
		return nil, err
	}
	if usedAt.Valid {
		invite.UsedAt = &usedAt.Time
	}
	if revokedAt.Valid {
		invite.RevokedAt = &revokedAt.Time
	}
	return invite, nil
}

func (r *coachOnboardingRepo) FindInviteByTokenHash(ctx context.Context, tokenHash string) (*models.CoachInvite, *models.CoachApplication, error) {
	invite := &models.CoachInvite{}
	var usedAt, revokedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT id, application_id, email, expires_at, used_at, revoked_at, created_at
		FROM coach_invites WHERE token_hash=$1`, tokenHash,
	).Scan(&invite.ID, &invite.ApplicationID, &invite.Email, &invite.ExpiresAt, &usedAt, &revokedAt, &invite.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInviteNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if usedAt.Valid {
		invite.UsedAt = &usedAt.Time
	}
	if revokedAt.Valid {
		invite.RevokedAt = &revokedAt.Time
	}
	app, err := r.FindApplicationByID(ctx, invite.ApplicationID)
	if err != nil {
		return nil, nil, err
	}
	return invite, app, nil
}

func (r *coachOnboardingRepo) AcceptInvite(ctx context.Context, invite *models.CoachInvite, app *models.CoachApplication, passwordHash string) (*models.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var usedAt, revokedAt sql.NullTime
	var expiresAt time.Time
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT i.used_at, i.revoked_at, i.expires_at, a.status
		FROM coach_invites i JOIN coach_applications a ON a.id=i.application_id
		WHERE i.id=$1 FOR UPDATE OF i, a`, invite.ID,
	).Scan(&usedAt, &revokedAt, &expiresAt, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInviteNotFound
		}
		return nil, err
	}
	if usedAt.Valid {
		return nil, ErrInviteUsed
	}
	if revokedAt.Valid {
		return nil, ErrInviteRevoked
	}
	if time.Now().After(expiresAt) {
		return nil, ErrInviteExpired
	}
	if status != models.ApplicationStatusApproved {
		return nil, ErrApplicationStatus
	}

	var existingID int
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE LOWER(email)=LOWER($1) LIMIT 1`, invite.Email).Scan(&existingID)
	if err == nil {
		return nil, ErrEmailExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	user := &models.User{
		Email:        normalizeEmail(invite.Email),
		PasswordHash: passwordHash,
		Role:         "COACH",
		Status:       models.UserStatusActive,
		FirstName:    app.FirstName,
		LastName:     app.LastName,
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, role, status, first_name, last_name)
		VALUES ($1,$2,'COACH','ACTIVE',$3,$4) RETURNING id, created_at, updated_at`,
		user.Email, user.PasswordHash, user.FirstName, user.LastName,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrEmailExists
		}
		return nil, err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO coach_profiles (user_id, bio, hourly_rate, specialties, languages, timezone)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (user_id) DO UPDATE SET bio=EXCLUDED.bio, hourly_rate=EXCLUDED.hourly_rate,
			specialties=EXCLUDED.specialties, languages=EXCLUDED.languages, timezone=EXCLUDED.timezone`,
		user.ID, app.Bio, app.HourlyRate, app.Specialties, app.Languages, defaultTimezone(app.Timezone))
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE coach_invites SET used_at=NOW() WHERE id=$1`, invite.ID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE coach_applications SET status='ACCEPTED', accepted_at=NOW(), updated_at=NOW() WHERE id=$1`, app.ID); err != nil {
		return nil, err
	}
	if err := insertEventTx(ctx, tx, app.ID, "INVITE_ACCEPTED", "APPLICANT", &user.ID, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return user, nil
}

func (r *coachOnboardingRepo) CreateDocument(ctx context.Context, appID int64, key, fileName, contentType string, size int64) (*models.CoachDocument, error) {
	doc := &models.CoachDocument{}
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO coach_application_documents (application_id, s3_key, file_name, content_type, size_bytes)
		VALUES ($1,$2,$3,$4,$5) RETURNING id, file_name, content_type, size_bytes, created_at`,
		appID, key, fileName, contentType, size,
	).Scan(&doc.ID, &doc.FileName, &doc.ContentType, &doc.SizeBytes, &doc.CreatedAt)
	return doc, err
}

func (r *coachOnboardingRepo) ConfirmDocument(ctx context.Context, appID, documentID int64) (*models.CoachDocument, error) {
	doc := &models.CoachDocument{}
	var confirmedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		UPDATE coach_application_documents SET confirmed_at=COALESCE(confirmed_at, NOW())
		WHERE id=$1 AND application_id=$2
		RETURNING id, file_name, content_type, size_bytes, confirmed_at, created_at`,
		documentID, appID,
	).Scan(&doc.ID, &doc.FileName, &doc.ContentType, &doc.SizeBytes, &confirmedAt, &doc.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	if confirmedAt.Valid {
		doc.ConfirmedAt = &confirmedAt.Time
	}
	return doc, nil
}

func (r *coachOnboardingRepo) GetDocument(ctx context.Context, appID, documentID int64) (*models.CoachDocument, error) {
	doc := &models.CoachDocument{}
	var confirmedAt sql.NullTime
	err := r.db.QueryRowContext(ctx, `
		SELECT id, s3_key, file_name, content_type, size_bytes, confirmed_at, created_at
		FROM coach_application_documents WHERE id=$1 AND application_id=$2`, documentID, appID,
	).Scan(&doc.ID, &doc.S3Key, &doc.FileName, &doc.ContentType, &doc.SizeBytes, &confirmedAt, &doc.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	if confirmedAt.Valid {
		doc.ConfirmedAt = &confirmedAt.Time
	}
	return doc, nil
}

func (r *coachOnboardingRepo) ListDocuments(ctx context.Context, appID int64) ([]*models.CoachDocument, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, file_name, content_type, size_bytes, confirmed_at, created_at
		FROM coach_application_documents WHERE application_id=$1 ORDER BY created_at`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var docs []*models.CoachDocument
	for rows.Next() {
		doc := &models.CoachDocument{}
		var confirmedAt sql.NullTime
		if err := rows.Scan(&doc.ID, &doc.FileName, &doc.ContentType, &doc.SizeBytes, &confirmedAt, &doc.CreatedAt); err != nil {
			return nil, err
		}
		if confirmedAt.Valid {
			doc.ConfirmedAt = &confirmedAt.Time
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (r *coachOnboardingRepo) CountDocuments(ctx context.Context, appID int64) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM coach_application_documents WHERE application_id=$1`, appID).Scan(&count)
	return count, err
}

func (r *coachOnboardingRepo) DeleteAllDocuments(ctx context.Context, appID int64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT s3_key FROM coach_application_documents WHERE application_id=$1`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM coach_application_documents WHERE application_id=$1`, appID); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *coachOnboardingRepo) AddEvent(ctx context.Context, appID int64, eventType, actorType string, actorID *int, payload map[string]interface{}) error {
	return insertEventTx(ctx, r.db, appID, eventType, actorType, actorID, payload)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

func insertEventTx(ctx context.Context, db execer, appID int64, eventType, actorType string, actorID *int, payload map[string]interface{}) error {
	var raw []byte
	var actor interface{}
	if payload != nil {
		raw, _ = json.Marshal(payload)
	}
	if actorID != nil {
		actor = *actorID
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO coach_application_events (application_id, event_type, actor_type, actor_id, payload)
		VALUES ($1,$2,$3,$4,$5)`, appID, eventType, actorType, actor, raw)
	return err
}

func (r *coachOnboardingRepo) ListEvents(ctx context.Context, appID int64) ([]*models.ApplicationEvent, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, event_type, actor_type, actor_id, payload, created_at
		FROM coach_application_events WHERE application_id=$1 ORDER BY created_at DESC`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*models.ApplicationEvent
	for rows.Next() {
		event := &models.ApplicationEvent{}
		var actorID sql.NullInt64
		var payload []byte
		if err := rows.Scan(&event.ID, &event.EventType, &event.ActorType, &actorID, &payload, &event.CreatedAt); err != nil {
			return nil, err
		}
		if actorID.Valid {
			v := int(actorID.Int64)
			event.ActorID = &v
		}
		if len(payload) > 0 {
			_ = json.Unmarshal(payload, &event.Payload)
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (r *coachOnboardingRepo) EnqueueEmail(ctx context.Context, to, subject, body string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO email_outbox (to_email, subject, body) VALUES ($1,$2,$3)`,
		normalizeEmail(to), subject, body)
	return err
}

func (r *coachOnboardingRepo) ClaimEmailBatch(ctx context.Context, limit int) ([]*models.OutboxEmail, error) {
	rows, err := r.db.QueryContext(ctx, `
		UPDATE email_outbox SET status='SENDING', updated_at=NOW()
		WHERE id IN (
			SELECT id FROM email_outbox
			WHERE status IN ('PENDING','FAILED') AND next_attempt_at <= NOW()
			ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED
		)
		RETURNING id, to_email, subject, body, attempts`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var emails []*models.OutboxEmail
	for rows.Next() {
		email := &models.OutboxEmail{}
		if err := rows.Scan(&email.ID, &email.ToEmail, &email.Subject, &email.Body, &email.Attempts); err != nil {
			return nil, err
		}
		emails = append(emails, email)
	}
	return emails, rows.Err()
}

func (r *coachOnboardingRepo) MarkEmailSent(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE email_outbox SET status='SENT', sent_at=NOW(), updated_at=NOW(), last_error='' WHERE id=$1`, id)
	return err
}

func (r *coachOnboardingRepo) MarkEmailFailed(ctx context.Context, id int64, sendErr string, maxAttempts int) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE email_outbox SET
			attempts=attempts+1,
			last_error=$2,
			status=CASE WHEN attempts+1 >= $3 THEN 'FAILED' ELSE 'PENDING' END,
			next_attempt_at=NOW() + (LEAST(attempts+1, 10) * INTERVAL '1 minute'),
			updated_at=NOW()
		WHERE id=$1`, id, sendErr, maxAttempts)
	return err
}

func (r *coachOnboardingRepo) ResetStaleSending(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE email_outbox SET status='PENDING', updated_at=NOW()
		WHERE status='SENDING' AND updated_at < NOW() - INTERVAL '10 minutes'`)
	return err
}

func (r *coachOnboardingRepo) ListAdminApplications(ctx context.Context, filters models.AdminApplicationFilters) ([]*models.CoachApplication, int, error) {
	conditions := []string{"1=1"}
	args := []interface{}{}
	pos := 1
	if filters.Status != "" {
		conditions = append(conditions, "status=$"+itoa(pos))
		args = append(args, filters.Status)
		pos++
	}
	if filters.Search != "" {
		conditions = append(conditions, "(first_name ILIKE $"+itoa(pos)+" OR last_name ILIKE $"+itoa(pos)+" OR email ILIKE $"+itoa(pos)+")")
		args = append(args, "%"+filters.Search+"%")
		pos++
	}
	where := strings.Join(conditions, " AND ")

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM coach_applications WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `SELECT ` + applicationColumns + ` FROM coach_applications WHERE ` + where +
		` ORDER BY created_at DESC LIMIT $` + itoa(pos) + ` OFFSET $` + itoa(pos+1)
	args = append(args, filters.Limit, filters.Offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var apps []*models.CoachApplication
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, 0, err
		}
		apps = append(apps, app)
	}
	return apps, total, rows.Err()
}

func (r *coachOnboardingRepo) ListAdminCoaches(ctx context.Context, search string, limit, offset int) ([]*models.AdminCoachListItem, error) {
	args := []interface{}{}
	where := "u.role='COACH'"
	if search != "" {
		where += " AND (u.first_name ILIKE $1 OR u.last_name ILIKE $1 OR u.email ILIKE $1)"
		args = append(args, "%"+search+"%")
	}
	query := `
		SELECT u.id, u.email, u.first_name, u.last_name, u.status, cp.hourly_rate, cp.specialties::text, u.created_at
		FROM users u LEFT JOIN coach_profiles cp ON cp.user_id=u.id
		WHERE ` + where + ` ORDER BY u.created_at DESC LIMIT $` + itoa(len(args)+1) + ` OFFSET $` + itoa(len(args)+2)
	args = append(args, limit, offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var coaches []*models.AdminCoachListItem
	for rows.Next() {
		item := &models.AdminCoachListItem{}
		var specialties sql.NullString
		var hourlyRate sql.NullFloat64
		if err := rows.Scan(&item.UserID, &item.Email, &item.FirstName, &item.LastName, &item.Status, &hourlyRate, &specialties, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.HourlyRate = hourlyRate.Float64
		item.Specialties = parseArray(specialties.String)
		coaches = append(coaches, item)
	}
	return coaches, rows.Err()
}

func (r *coachOnboardingRepo) UpdateCoachStatus(ctx context.Context, userID int, status string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET status=$1, updated_at=NOW() WHERE id=$2 AND role='COACH'`, status, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrCoachNotFound
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func defaultTimezone(tz string) string {
	if strings.TrimSpace(tz) == "" {
		return "Europe/Moscow"
	}
	return tz
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
