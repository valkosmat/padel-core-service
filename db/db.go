package db

import (
	"context"
	"database/sql"
	"embed"
	"time"

	// Используем stdlib-совместимый драйвер pgx/v5
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

const migrationLockID int64 = 0x706164656c // "padel"

func InitDB(dsn string) (*sql.DB, error) {
	return InitDBWithOptions(dsn, true)
}

func InitDBWithOptions(dsn string, autoMigrate bool) (*sql.DB, error) {
	database, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}

	// Настраиваем Goose на использование встроенной файловой системы
	goose.SetBaseFS(embedMigrations)

	if err := goose.SetDialect("postgres"); err != nil {
		_ = database.Close()
		return nil, err
	}

	if autoMigrate {
		if err := Migrate(database); err != nil {
			_ = database.Close()
			return nil, err
		}
	}

	return database, nil
}

// Migrate применяет миграции под межпроцессной блокировкой Postgres.
// Это безопасно при запуске нескольких реплик core-api одновременно.
func Migrate(database *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	conn, err := database.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return err
	}
	defer func() {
		unlockCtx, unlockCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer unlockCancel()
		_, _ = conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationLockID)
	}()

	return goose.Up(database, "migrations")
}
