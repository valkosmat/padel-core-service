package db

import (
	"database/sql"
	"embed"

	// Используем stdlib-совместимый драйвер pgx/v5
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

func InitDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}

	// Настраиваем Goose на использование встроенной файловой системы
	goose.SetBaseFS(embedMigrations)

	if err := goose.SetDialect("postgres"); err != nil {
		return nil, err
	}

	// Запускаем миграции автоматически при старте
	if err := goose.Up(db, "migrations"); err != nil {
		return nil, err
	}

	return db, nil
}
