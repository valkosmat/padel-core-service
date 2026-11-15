package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseDSN string
	AutoMigrate bool
	KafkaBroker string
	KafkaTopic  string

	PublicBaseURL string
	VideoBucket   string

	EmailMode    string
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPass     string
	SMTPFrom     string
	SMTPTLS      bool
	EmailWorkers bool

	InviteTTLHours int
	ConsentVersion string

	AdminBootstrapEmail    string
	AdminBootstrapPassword string

	CoachDocsBucket   string
	CoachDocsMaxFiles int
	CoachDocsMaxBytes int64
}

func Load() *Config {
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
		AutoMigrate: getEnvBool("DB_AUTO_MIGRATE", true),
		KafkaBroker: getEnv("KAFKA_BROKER", "localhost:9092"),
		KafkaTopic:  getEnv("KAFKA_TOPIC", "video-processing"),

		PublicBaseURL: getEnv("PUBLIC_BASE_URL", "http://localhost:5173"),
		VideoBucket:   getEnv("MINIO_BUCKET", "padel-video-bucket"),

		EmailMode:    getEnv("EMAIL_MODE", "log"),
		SMTPHost:     getEnv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:     getEnvInt("SMTP_PORT", 587),
		SMTPUser:     getEnv("SMTP_USER", ""),
		SMTPPass:     getEnv("SMTP_PASS", ""),
		SMTPFrom:     getEnv("SMTP_FROM", getEnv("SMTP_USER", "no-reply@padel.local")),
		SMTPTLS:      getEnvBool("SMTP_TLS", true),
		EmailWorkers: getEnvBool("EMAIL_WORKER_ENABLED", true),

		InviteTTLHours: getEnvInt("INVITE_TTL_HOURS", 48),
		ConsentVersion: getEnv("CONSENT_VERSION", "2026-11-01"),

		AdminBootstrapEmail:    getEnv("ADMIN_BOOTSTRAP_EMAIL", ""),
		AdminBootstrapPassword: getEnv("ADMIN_BOOTSTRAP_PASSWORD", ""),

		CoachDocsBucket:   getEnv("COACH_DOCS_BUCKET", "padel-coach-docs"),
		CoachDocsMaxFiles: getEnvInt("COACH_DOCS_MAX_FILES", 5),
		CoachDocsMaxBytes: int64(getEnvInt("COACH_DOCS_MAX_BYTES", 10*1024*1024)),
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if value, exists := os.LookupEnv(key); exists {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if value, exists := os.LookupEnv(key); exists {
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return fallback
}
