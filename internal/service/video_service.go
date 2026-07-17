package service

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/storage"
)

type VideoService interface {
	InitUpload(ctx context.Context, userID int, fileName string) (*models.PresignedURLResponseDTO, error)
	ConfirmUpload(ctx context.Context, userID int, videoID int) error
}

type videoService struct {
	repo    repository.VideoRepository
	storage storage.StorageService
}

func NewVideoService(repo repository.VideoRepository, storage storage.StorageService) VideoService {
	return &videoService{
		repo:    repo,
		storage: storage,
	}
}

func (s *videoService) InitUpload(ctx context.Context, userID int, fileName string) (*models.PresignedURLResponseDTO, error) {
	// 1. Генерируем уникальный путь (Key) для S3.
	// Формат: uploads/user_{id}/{timestamp}_{original_ext}
	ext := filepath.Ext(fileName)
	timestamp := time.Now().Unix()
	s3Key := fmt.Sprintf("uploads/user_%d/%d%s", userID, timestamp, ext)

	// 2. Создаем запись в базе в статусе PENDING
	video := &models.Video{
		OwnerID: userID,
		S3Key:   s3Key,
		Status:  "PENDING",
	}

	if err := s.repo.Create(ctx, video); err != nil {
		return nil, fmt.Errorf("failed to create video record: %w", err)
	}

	// 3. Генерируем Presigned URL, которая будет жить 15 минут
	presignedURL, err := s.storage.GeneratePresignedURL(ctx, s3Key, 15*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("failed to generate presigned url: %w", err)
	}

	return &models.PresignedURLResponseDTO{
		VideoID:      video.ID,
		S3Key:        s3Key,
		PresignedURL: presignedURL,
	}, nil
}

func (s *videoService) ConfirmUpload(ctx context.Context, userID int, videoID int) error {
	// Меняем статус видео. Здесь мы требуем userID, чтобы другой пользователь
	// не мог подтвердить (или изменить) чужое видео.
	if err := s.repo.UpdateStatus(ctx, videoID, userID, "ANALYZING"); err != nil {
		return fmt.Errorf("failed to confirm upload: %w", err)
	}

	// TODO: В будущем здесь мы отправим сообщение в Kafka/RabbitMQ
	// чтобы Python-воркер начал анализировать видео.

	return nil
}
