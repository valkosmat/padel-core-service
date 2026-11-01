package service

import (
	"context"
	"log"
	"time"

	"padel-core-service/internal/email"
	"padel-core-service/internal/repository"
)

const maxEmailAttempts = 5

type EmailOutboxService struct {
	repo   repository.CoachOnboardingRepository
	sender email.Sender
}

func NewEmailOutboxService(repo repository.CoachOnboardingRepository, sender email.Sender) *EmailOutboxService {
	return &EmailOutboxService{repo: repo, sender: sender}
}

func (s *EmailOutboxService) Start(ctx context.Context) {
	_ = s.repo.ResetStaleSending(ctx)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.processBatch(ctx)
			}
		}
	}()
}

func (s *EmailOutboxService) processBatch(ctx context.Context) {
	emails, err := s.repo.ClaimEmailBatch(ctx, 10)
	if err != nil {
		log.Printf("email outbox: claim failed: %v", err)
		return
	}
	for _, item := range emails {
		if err := s.sender.Send(ctx, item.ToEmail, item.Subject, item.Body); err != nil {
			log.Printf("email outbox: send to %s failed: %v", item.ToEmail, err)
			_ = s.repo.MarkEmailFailed(ctx, item.ID, err.Error(), maxEmailAttempts)
			continue
		}
		_ = s.repo.MarkEmailSent(ctx, item.ID)
	}
}
