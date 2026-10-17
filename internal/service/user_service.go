package service

import (
	"context"
	"database/sql"
	"errors"
	"padel-core-service/internal/auth"
	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

type UserService interface {
	RegisterUser(ctx context.Context, dto models.CreateUserDTO) (*models.AuthResponse, error)
	LoginUser(ctx context.Context, dto models.LoginDTO) (*models.AuthResponse, error)
	GetUserProfile(ctx context.Context, userID int) (*models.User, error)
}

type userService struct {
	repo     repository.UserRepository
	coachSvc CoachProfileService
}

func NewUserService(repo repository.UserRepository, coachSvc CoachProfileService) UserService {
	return &userService{repo: repo, coachSvc: coachSvc}
}

func (s *userService) RegisterUser(ctx context.Context, dto models.CreateUserDTO) (*models.AuthResponse, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(dto.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	role := "STUDENT"
	if dto.IsCoach {
		role = "COACH"
	}

	user := &models.User{
		Email:        dto.Email,
		PasswordHash: string(hash),
		Role:         role,
		FirstName:    dto.FirstName,
		LastName:     dto.LastName,
	}

	// Сохраняем в БД
	if err := s.repo.Create(ctx, user); err != nil {
		return nil, err
	}

	// Если это тренер — создаем профиль тренера
	if dto.IsCoach {
		coachProfile := &models.CoachProfile{
			UserID:      user.ID,
			Bio:         dto.CoachBio,
			HourlyRate:  dto.HourlyRate,
			Specialties: dto.Specialties,
			Languages:   dto.Languages,
			Timezone:    dto.Timezone,
			CalendarURL: dto.CalendarURL,
		}
		if err := s.coachSvc.CreateCoachProfile(ctx, coachProfile); err != nil {
			return nil, err
		}
	}

	// Генерируем JWT токен
	token, err := auth.GenerateToken(user.ID, user.Role)
	if err != nil {
		return nil, err
	}

	// Возвращаем связку Пользователь + Токен
	return &models.AuthResponse{
		User:  user,
		Token: token,
	}, nil
}

func (s *userService) LoginUser(ctx context.Context, dto models.LoginDTO) (*models.AuthResponse, error) {
	// 1. Ищем пользователя в БД
	user, err := s.repo.FindByEmail(ctx, dto.Email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("invalid email or password") // Безопасная ошибка для клиента
		}
		return nil, err
	}

	// 2. Проверяем хэш пароля
	err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(dto.Password))
	if err != nil {
		return nil, errors.New("invalid email or password")
	}

	// 3. Генерируем новый токен
	token, err := auth.GenerateToken(user.ID, user.Role)
	if err != nil {
		return nil, err
	}

	return &models.AuthResponse{
		User:  user,
		Token: token,
	}, nil
}

func (s *userService) GetUserProfile(ctx context.Context, userID int) (*models.User, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}
	return user, nil
}
