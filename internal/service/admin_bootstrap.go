package service

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

// BootstrapAdmin creates the first administrator when the matching env vars are set.
// It never promotes an existing non-admin account.
func BootstrapAdmin(ctx context.Context, repo repository.UserRepository, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return nil
	}
	existing, err := repo.FindByEmail(ctx, email)
	if err == nil {
		if existing.Role == "ADMIN" {
			return nil
		}
		log.Printf("admin bootstrap: %s already exists with role %s, skipping", email, existing.Role)
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	user := &models.User{
		Email:        email,
		PasswordHash: string(hash),
		Role:         "ADMIN",
		Status:       models.UserStatusActive,
		FirstName:    "Padel",
		LastName:     "Admin",
	}
	if err := repo.Create(ctx, user); err != nil {
		return err
	}
	log.Printf("admin bootstrap: created admin %s", email)
	return nil
}
