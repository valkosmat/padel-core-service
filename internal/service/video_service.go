package service

import (
	"context"
	"fmt"
	"padel-core-service/internal/broker"
	"path/filepath"
	"time"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/storage"
)

type VideoService interface {
	InitUpload(ctx context.Context, userID int, fileName string) (*models.PresignedURLResponseDTO, error)
	ConfirmUpload(ctx context.Context, userID int, videoID int) error
	ListUserVideos(ctx context.Context, userID int) ([]*models.Video, error)
	GetVideoClips(ctx context.Context, userID int, videoID int) ([]*models.VideoClip, error)
	// Trigger video processing after payment
	TriggerProcessing(ctx context.Context, videoID int, orderID int) error
}

type videoService struct {
	repo     repository.VideoRepository
	storage  storage.StorageService
	producer broker.EventProducer
}

func NewVideoService(repo repository.VideoRepository, storage storage.StorageService, producer broker.EventProducer) VideoService {
	return &videoService{
		repo:     repo,
		storage:  storage,
		producer: producer,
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
	// Подтверждаем загрузку - статус остается PENDING (обработка начнется после оплаты)
	if err := s.repo.UpdateStatus(ctx, videoID, userID, "PENDING"); err != nil {
		return fmt.Errorf("failed to confirm upload: %w", err)
	}
	return nil
}

func (s *videoService) TriggerProcessing(ctx context.Context, videoID int, orderID int) error {
	// 1. Меняем статус на ANALYZING
	if err := s.repo.UpdateStatus(ctx, videoID, 0, "ANALYZING"); err != nil {
		return fmt.Errorf("failed to update video status: %w", err)
	}

	// 2. Получаем видео для S3Key
	video, err := s.repo.FindByID(ctx, videoID)
	if err != nil {
		return fmt.Errorf("failed to get video: %w", err)
	}

	// 3. Отправляем событие в Kafka с orderID
	event := broker.VideoAnalysisEvent{
		VideoID: video.ID,
		S3Key:   video.S3Key,
		OwnerID: video.OwnerID,
		OrderID: orderID,
	}

	if err := s.producer.PublishVideoReadyEvent(ctx, event); err != nil {
		// Откатываем статус при ошибке
		_ = s.repo.UpdateStatus(ctx, videoID, 0, "PENDING")
		fmt.Printf("ERROR: Failed to publish to kafka for video %d: %v\n", videoID, err)
		return err
	}

	return nil
}

func (s *videoService) ListUserVideos(ctx context.Context, userID int) ([]*models.Video, error) {
	return s.repo.FindByOwner(ctx, userID)
}

func (s *videoService) GetVideoClips(ctx context.Context, userID int, videoID int) ([]*models.VideoClip, error) {
	// Сначала проверяем, что видео принадлежит пользователю
	video, err := s.repo.FindByID(ctx, videoID)
	if err != nil {
		return nil, err
	}
	if video.OwnerID != userID {
		return nil, fmt.Errorf("video not found")
	}
	return s.repo.FindClipsByVideoID(ctx, videoID)
}
