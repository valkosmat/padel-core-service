package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"padel-core-service/internal/models"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrEmailExists — признак того, что email уже занят (unique violation)
var ErrEmailExists = errors.New("email already registered")

// Интерфейс позволяет легко написать Mock для тестов сервиса
type UserRepository interface {
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindByID(ctx context.Context, id int) (*models.User, error)

	// Coach Profile
	GetCoachProfile(ctx context.Context, userID int) (*models.CoachProfile, error)
	CreateCoachProfile(ctx context.Context, userID int) error
	CreateCoachProfileWithData(ctx context.Context, profile *models.CoachProfile) error
	UpdateCoachProfile(ctx context.Context, userID int, dto models.CoachProfileUpdateDTO) (*models.CoachProfile, error)
	GetCoachPublicProfile(ctx context.Context, userID int) (*models.CoachPublicProfile, error)
	ListCoaches(ctx context.Context, filters models.CoachListFilters) ([]*models.CoachPublicProfile, error)
}

type userRepo struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) UserRepository {
	return &userRepo{db: db}
}

func (r *userRepo) Create(ctx context.Context, user *models.User) error {
	query := `
		INSERT INTO users (email, password_hash, role, status, first_name, last_name)
		VALUES ($1, $2, $3, 'ACTIVE', $4, $5)
		RETURNING id, status, created_at, updated_at
	`

	// Используем QueryRowContext для поддержки таймаутов от API
	err := r.db.QueryRowContext(ctx, query,
		user.Email,
		user.PasswordHash,
		user.Role,
		user.FirstName,
		user.LastName,
	).Scan(&user.ID, &user.Status, &user.CreatedAt, &user.UpdatedAt)

	// Email уже есть в БД (unique constraint users_email_key)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrEmailExists
	}

	return err
}

func (r *userRepo) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	query := `
		SELECT id, email, password_hash, role, status, first_name, last_name, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
	`
	user := &models.User{}
	err := r.db.QueryRowContext(ctx, query, email).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&user.Status,
		&user.FirstName,
		&user.LastName,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return nil, err // Если пользователь не найден, вернет sql.ErrNoRows
	}
	return user, nil
}

func (r *userRepo) FindByID(ctx context.Context, id int) (*models.User, error) {
	query := `
		SELECT id, email, password_hash, role, status, first_name, last_name, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	user := &models.User{}
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&user.Status,
		&user.FirstName,
		&user.LastName,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

// GetCoachProfile возвращает полный профиль тренера (для самого тренера)
func (r *userRepo) GetCoachProfile(ctx context.Context, userID int) (*models.CoachProfile, error) {
	query := `
		SELECT cp.user_id, cp.bio, cp.hourly_rate, cp.avatar_url, cp.specialties, cp.languages, cp.timezone, cp.calendar_url, cp.created_at, cp.updated_at
		FROM coach_profiles cp
		WHERE cp.user_id = $1
	`
	profile := &models.CoachProfile{}
	var avatarURL, calendarURL sql.NullString
	var specialtiesStr, languagesStr string
	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&profile.UserID,
		&profile.Bio,
		&profile.HourlyRate,
		&avatarURL,
		&specialtiesStr,
		&languagesStr,
		&profile.Timezone,
		&calendarURL,
		&profile.CreatedAt,
		&profile.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if avatarURL.Valid {
		profile.AvatarURL = avatarURL.String
	}
	if calendarURL.Valid {
		profile.CalendarURL = calendarURL.String
	}
	// Parse PostgreSQL array format: {a,b,c} -> []string
	profile.Specialties = parseArray(specialtiesStr)
	profile.Languages = parseArray(languagesStr)
	return profile, nil
}

func parseArray(s string) []string {
	s = strings.Trim(s, "{}")
	if s == "" {
		return []string{}
	}
	parts := strings.Split(s, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// UpdateCoachProfile обновляет профиль тренера (частично)
func (r *userRepo) UpdateCoachProfile(ctx context.Context, userID int, dto models.CoachProfileUpdateDTO) (*models.CoachProfile, error) {
	// Сначала получаем текущий профиль
	current, err := r.GetCoachProfile(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Применяем изменения
	if dto.Bio != nil {
		current.Bio = *dto.Bio
	}
	if dto.HourlyRate != nil {
		current.HourlyRate = *dto.HourlyRate
	}
	if dto.AvatarURL != nil {
		current.AvatarURL = *dto.AvatarURL
	}
	if dto.Specialties != nil {
		current.Specialties = *dto.Specialties
	}
	if dto.Languages != nil {
		current.Languages = *dto.Languages
	}
	if dto.Timezone != nil {
		current.Timezone = *dto.Timezone
	}
	if dto.CalendarURL != nil {
		current.CalendarURL = *dto.CalendarURL
	}

	// Обновляем в БД
	query := `
		UPDATE coach_profiles
		SET bio = $1, hourly_rate = $2, avatar_url = $3, specialties = $4, languages = $5, timezone = $6, calendar_url = $7, updated_at = NOW()
		WHERE user_id = $8
		RETURNING created_at, updated_at
	`
	err = r.db.QueryRowContext(ctx, query,
		current.Bio,
		current.HourlyRate,
		current.AvatarURL,
		current.Specialties,
		current.Languages,
		current.Timezone,
		current.CalendarURL,
		userID,
	).Scan(&current.CreatedAt, &current.UpdatedAt)
	if err != nil {
		return nil, err
	}

	return current, nil
}

// GetCoachPublicProfile возвращает публичный профиль для каталога
func (r *userRepo) GetCoachPublicProfile(ctx context.Context, userID int) (*models.CoachPublicProfile, error) {
	query := `
		SELECT u.id, u.first_name, u.last_name, cp.avatar_url, cp.bio, cp.hourly_rate, cp.specialties, cp.languages, cp.timezone, cp.calendar_url
		FROM users u
		JOIN coach_profiles cp ON cp.user_id = u.id
		WHERE u.id = $1 AND u.role = 'COACH' AND u.status = 'ACTIVE'
	`
	profile := &models.CoachPublicProfile{}
	var specialtiesStr, languagesStr string
	var avatarURL, calendarURL sql.NullString
	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&profile.UserID,
		&profile.FirstName,
		&profile.LastName,
		&avatarURL,
		&profile.Bio,
		&profile.HourlyRate,
		&specialtiesStr,
		&languagesStr,
		&profile.Timezone,
		&calendarURL,
	)
	if err != nil {
		return nil, err
	}
	if avatarURL.Valid {
		profile.AvatarURL = avatarURL.String
	}
	if calendarURL.Valid {
		profile.CalendarURL = calendarURL.String
	}
	profile.Specialties = parseArray(specialtiesStr)
	profile.Languages = parseArray(languagesStr)
	return profile, nil
}

// CreateCoachProfile создает пустой профиль тренера
func (r *userRepo) CreateCoachProfile(ctx context.Context, userID int) error {
	query := `
		INSERT INTO coach_profiles (user_id, bio, hourly_rate, specialties, languages, timezone)
		VALUES ($1, '', 0, '{}', '{}', 'Europe/Moscow')
		ON CONFLICT (user_id) DO NOTHING
		RETURNING user_id
	`
	var returnedID int
	err := r.db.QueryRowContext(ctx, query, userID).Scan(&returnedID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	return nil
}

// CreateCoachProfileWithData создает профиль тренера с данными
func (r *userRepo) CreateCoachProfileWithData(ctx context.Context, profile *models.CoachProfile) error {
	query := `
		INSERT INTO coach_profiles (user_id, bio, hourly_rate, specialties, languages, timezone, calendar_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id) DO UPDATE SET
			bio = EXCLUDED.bio,
			hourly_rate = EXCLUDED.hourly_rate,
			specialties = EXCLUDED.specialties,
			languages = EXCLUDED.languages,
			timezone = EXCLUDED.timezone,
			calendar_url = EXCLUDED.calendar_url
		RETURNING user_id
	`
	var returnedID int
	err := r.db.QueryRowContext(ctx, query,
		profile.UserID,
		profile.Bio,
		profile.HourlyRate,
		profile.Specialties,
		profile.Languages,
		profile.Timezone,
		profile.CalendarURL,
	).Scan(&returnedID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	return nil
}

// ListCoaches возвращает список тренеров для каталога с фильтрами и поиском
func (r *userRepo) ListCoaches(ctx context.Context, filters models.CoachListFilters) ([]*models.CoachPublicProfile, error) {
	conditions := []string{"u.role = 'COACH'", "u.status = 'ACTIVE'"}
	args := []interface{}{}
	argPos := 1

	if filters.Search != "" {
		conditions = append(conditions, fmt.Sprintf("(u.first_name ILIKE $%d OR u.last_name ILIKE $%d OR cp.bio ILIKE $%d)", argPos, argPos, argPos))
		args = append(args, "%"+filters.Search+"%")
		argPos++
	}

	if len(filters.Specialties) > 0 {
		placeholders := make([]string, len(filters.Specialties))
		for i := range filters.Specialties {
			placeholders[i] = fmt.Sprintf("$%d", argPos)
			args = append(args, filters.Specialties[i])
			argPos++
		}
		conditions = append(conditions, fmt.Sprintf("cp.specialties && ARRAY[%s]", strings.Join(placeholders, ",")))
	}

	if len(filters.Languages) > 0 {
		placeholders := make([]string, len(filters.Languages))
		for i := range filters.Languages {
			placeholders[i] = fmt.Sprintf("$%d", argPos)
			args = append(args, filters.Languages[i])
			argPos++
		}
		conditions = append(conditions, fmt.Sprintf("cp.languages && ARRAY[%s]", strings.Join(placeholders, ",")))
	}

	if filters.MinRate != nil {
		conditions = append(conditions, fmt.Sprintf("cp.hourly_rate >= $%d", argPos))
		args = append(args, *filters.MinRate)
		argPos++
	}

	if filters.MaxRate != nil {
		conditions = append(conditions, fmt.Sprintf("cp.hourly_rate <= $%d", argPos))
		args = append(args, *filters.MaxRate)
		argPos++
	}

	whereClause := strings.Join(conditions, " AND ")

	query := fmt.Sprintf(`
		SELECT u.id, u.first_name, u.last_name, cp.avatar_url, cp.bio, cp.hourly_rate, cp.specialties, cp.languages, cp.timezone, cp.calendar_url
		FROM users u
		JOIN coach_profiles cp ON cp.user_id = u.id
		WHERE %s
		ORDER BY u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereClause, argPos, argPos+1)

	args = append(args, filters.Limit, filters.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var coaches = []*models.CoachPublicProfile{}
	for rows.Next() {
		p := &models.CoachPublicProfile{}
		var specialtiesStr, languagesStr string
		var avatarURL, calendarURL sql.NullString
		if err := rows.Scan(
			&p.UserID,
			&p.FirstName,
			&p.LastName,
			&avatarURL,
			&p.Bio,
			&p.HourlyRate,
			&specialtiesStr,
			&languagesStr,
			&p.Timezone,
			&calendarURL,
		); err != nil {
			return nil, err
		}
		if avatarURL.Valid {
			p.AvatarURL = avatarURL.String
		}
		if calendarURL.Valid {
			p.CalendarURL = calendarURL.String
		}
		p.Specialties = parseArray(specialtiesStr)
		p.Languages = parseArray(languagesStr)
		coaches = append(coaches, p)
	}
	return coaches, rows.Err()
}
