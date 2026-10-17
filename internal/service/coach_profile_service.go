package service

import (
	"context"
	"database/sql"
	"errors"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
)

type CoachProfileService interface {
	GetMyProfile(ctx context.Context, userID int) (*models.CoachProfile, error)
	UpdateMyProfile(ctx context.Context, userID int, dto models.CoachProfileUpdateDTO) (*models.CoachProfile, error)
	GetPublicProfile(ctx context.Context, userID int) (*models.CoachPublicProfile, error)
	ListCoaches(ctx context.Context, filters models.CoachListFilters) ([]*models.CoachPublicProfile, error)
	CreateCoachProfile(ctx context.Context, profile *models.CoachProfile) error
}

var ErrNotCoach = errors.New("user is not a coach")

type coachProfileService struct {
	repo repository.UserRepository
}

func NewCoachProfileService(repo repository.UserRepository) CoachProfileService {
	return &coachProfileService{repo: repo}
}

func (s *coachProfileService) GetMyProfile(ctx context.Context, userID int) (*models.CoachProfile, error) {
	profile, err := s.repo.GetCoachProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotCoach
		}
		return nil, err
	}
	return profile, nil
}

func (s *coachProfileService) UpdateMyProfile(ctx context.Context, userID int, dto models.CoachProfileUpdateDTO) (*models.CoachProfile, error) {
	// Сначала проверяем, существует ли профиль
	_, err := s.repo.GetCoachProfile(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Профиля нет — создаем пустой
			if err := s.repo.CreateCoachProfile(ctx, userID); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return s.repo.UpdateCoachProfile(ctx, userID, dto)
}

func (s *coachProfileService) GetPublicProfile(ctx context.Context, userID int) (*models.CoachPublicProfile, error) {
	return s.repo.GetCoachPublicProfile(ctx, userID)
}

func (s *coachProfileService) ListCoaches(ctx context.Context, filters models.CoachListFilters) ([]*models.CoachPublicProfile, error) {
	if filters.Limit <= 0 {
		filters.Limit = 20
	}
	if filters.Limit > 100 {
		filters.Limit = 100
	}
	if filters.Offset < 0 {
		filters.Offset = 0
	}
	return s.repo.ListCoaches(ctx, filters)
}

func (s *coachProfileService) CreateCoachProfile(ctx context.Context, profile *models.CoachProfile) error {
	return s.repo.CreateCoachProfileWithData(ctx, profile)
}
