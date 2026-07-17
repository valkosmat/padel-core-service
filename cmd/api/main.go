package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"padel-core-service/internal/handler"
	"padel-core-service/internal/middleware"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/service"
	"padel-core-service/internal/storage"

	"padel-core-service/db"

	"github.com/gin-gonic/gin"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/padel?sslmode=disable"
	}

	// Инициализируем БД и накатываем миграции
	database, err := db.InitDB(dsn)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	defer database.Close()

	bucketName := "padel-video-bucket"
	s3Service, err := storage.NewS3Service(context.Background(), bucketName)
	if err != nil {
		log.Fatalf("Failed to initialize S3 client: %v", err)
	}

	videoRepo := repository.NewVideoRepository(database)
	videoService := service.NewVideoService(videoRepo, s3Service)
	videoHandler := handler.NewVideoHandler(videoService)

	userRepo := repository.NewUserRepository(database)
	userService := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)

	r := gin.Default()

	// 2. Регистрируем эндпоинт
	api := r.Group("/api/v1")
	{
		api.POST("/register", userHandler.Register)
		api.POST("/login", userHandler.Login)
	}

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	protectedAPI := r.Group("/api/v1")
	protectedAPI.Use(middleware.RequireAuth())
	{
		// Этот эндпоинт теперь защищен. Если X-User-ID нет, до GetMe запрос не дойдет
		protectedAPI.GET("/users/me", userHandler.GetMe)
		protectedAPI.POST("/videos/presigned-url", videoHandler.GetPresignedURL)
		protectedAPI.POST("/videos/:id/complete", videoHandler.ConfirmUpload)

		// В будущем сюда же добавятся:
		// protectedAPI.POST("/videos", videoHandler.CreateVideo)
		// protectedAPI.GET("/orders", orderHandler.GetMyOrders)
	}

	// Запуск сервера
	log.Println("Starting Core Service on :8080...")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("failed to run server: %v", err)
	}
}
