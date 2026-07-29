package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseDSN string
	KafkaBroker string
}

func Load() *Config {
	// Пытаемся загрузить .env файл.
	// В Docker его может не быть, это нормально, поэтому ошибку можно проигнорировать
	_ = godotenv.Load()

	dbHost := getEnv("DB_HOST", "127.0.0.1")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "padel_user")
	dbPassword := getEnv("DB_PASSWORD", "padel_password")
	dbName := getEnv("DB_NAME", "padel_db")

	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		dbUser, dbPassword, dbHost, dbPort, dbName,
	)

	return &Config{
		DatabaseDSN: dsn,
		KafkaBroker: getEnv("KAFKA_BROKER", "localhost:9092"),
	}
}

// getEnv возвращает значение переменной окружения или fallback, если её нет
func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
