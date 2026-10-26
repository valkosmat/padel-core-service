package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"padel-core-service/internal/broker"
	"padel-core-service/internal/config"
	"padel-core-service/internal/handler"
	"padel-core-service/internal/middleware"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/service"
	"padel-core-service/internal/storage"

	"padel-core-service/db"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/padel?sslmode=disable"
	}
	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "padel_user")
	dbPassword := getEnv("DB_PASSWORD", "padel_password") // Тот, что в docker-compose.yml для postgres
	dbName := getEnv("DB_NAME", "padel_db")

	dsn = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		dbUser, dbPassword, dbHost, dbPort, dbName,
	)
	dsn = "postgres://padel_user:padel_password@postgres-db:5432/padel_db?sslmode=disable"

	// Инициализируем БД и накатываем миграции
	database, err := db.InitDB(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	defer database.Close()

	bucketName := "padel-video-bucket"
	s3Service, err := storage.NewS3Service(context.Background(), bucketName)
	if err != nil {
		log.Fatalf("Failed to initialize S3 client: %v", err)
	}

	//kafkaBrokerURL := getEnv("KAFKA_BROKER", "kafka:9092") // Имя контейнера из docker-compose
	kafkaTopic := "video-processing" // Название топика
	producer := broker.NewKafkaProducer(cfg.KafkaBroker, kafkaTopic)

	videoRepo := repository.NewVideoRepository(database)
	videoService := service.NewVideoService(videoRepo, s3Service, producer)
	videoHandler := handler.NewVideoHandler(videoService)

	userRepo := repository.NewUserRepository(database)
	coachProfileService := service.NewCoachProfileService(userRepo)
	userService := service.NewUserService(userRepo, coachProfileService)
	userHandler := handler.NewUserHandler(userService)

	coachProfileHandler := handler.NewCoachProfileHandler(coachProfileService)

	orderService := service.NewOrderService(
		repository.NewOrderRepository(database),
		videoRepo,
		userRepo,
		service.NewNotificationService(repository.NewNotificationRepository(database)),
		videoService,
		repository.NewClipCommentRepository(database),
	)
	orderHandler := handler.NewOrderHandler(orderService)

	notificationService := service.NewNotificationService(repository.NewNotificationRepository(database))
	notificationHandler := handler.NewNotificationHandler(notificationService)

	r := gin.Default()

	// 2. Регистрируем эндпоинт
	api := r.Group("/api/v1")
	{
		api.POST("/register", userHandler.Register)
		api.POST("/login", userHandler.Login)
	}

	r.GET("/health", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	protectedAPI := r.Group("/api/v1")
	protectedAPI.Use(middleware.RequireAuth())
	{
		// Этот эндпоинт теперь защищен. Если X-User-ID нет, до GetMe запрос не дойдет
		protectedAPI.GET("/users/me", userHandler.GetMe)
		protectedAPI.POST("/videos/presigned-url", videoHandler.GetPresignedURL)
		protectedAPI.POST("/videos/:id/complete", videoHandler.ConfirmUpload)
		protectedAPI.GET("/videos", videoHandler.ListVideos)
		protectedAPI.GET("/videos/:id/clips", videoHandler.GetClips)

		// Coach Profile (тренер управляет своим профилем)
		protectedAPI.GET("/coach/profile", coachProfileHandler.GetMyProfile)
		protectedAPI.PATCH("/coach/profile", coachProfileHandler.UpdateMyProfile)

		// Orders
		protectedAPI.POST("/orders", orderHandler.CreateOrder)
		protectedAPI.GET("/orders", orderHandler.GetMyOrders)
		protectedAPI.GET("/orders/:id", orderHandler.GetOrder)
		protectedAPI.GET("/orders/:id/analysis", orderHandler.GetStudentOrderDetail)
		protectedAPI.GET("/orders/:id/clips/:clipId/comments", orderHandler.GetStudentClipComments)
		protectedAPI.GET("/coach/orders", orderHandler.GetCoachOrders)

		// Coach Dashboard
		protectedAPI.GET("/coach/orders/:id", orderHandler.GetCoachOrderDetail)
		protectedAPI.PATCH("/coach/orders/:id/status", orderHandler.UpdateOrderStatusByCoach)
		protectedAPI.POST("/coach/orders/:id/analysis", orderHandler.UploadAnalysis)
		protectedAPI.POST("/coach/orders/:id/clips/:clipId/comments", orderHandler.CreateClipComment)
		protectedAPI.GET("/coach/orders/:id/clips/:clipId/comments", orderHandler.GetCoachClipComments)
		protectedAPI.PUT("/coach/orders/:id/clips/:clipId/comments/:commentId", orderHandler.UpdateClipComment)
		protectedAPI.DELETE("/coach/orders/:id/clips/:clipId/comments/:commentId", orderHandler.DeleteClipComment)

		// В будущем сюда же добавятся:
		// protectedAPI.POST("/videos", videoHandler.CreateVideo)
		// protectedAPI.GET("/orders", orderHandler.GetMyOrders)
	}

	// Публичные маршруты каталога тренеров (не требуют авторизации тренера, но нужна аутентификация пользователя)
	publicCoaches := r.Group("/api/v1")
	publicCoaches.Use(middleware.RequireAuth())
	{
		publicCoaches.GET("/coaches", coachProfileHandler.ListCoaches)
		publicCoaches.GET("/coaches/:id", coachProfileHandler.GetPublicProfile)
	}

	// Webhooks (public, no auth)
	r.POST("/api/v1/webhooks/yookassa", orderHandler.YooKassaWebhook)
	r.POST("/api/v1/webhooks/yookassa-test", orderHandler.TestYooKassaWebhook)

	// Notifications
	protectedAPI.GET("/notifications", notificationHandler.GetNotifications)
	protectedAPI.GET("/notifications/unread-count", notificationHandler.GetUnreadCount)
	protectedAPI.POST("/notifications/read", notificationHandler.MarkAsRead)
	protectedAPI.POST("/notifications/read-all", notificationHandler.MarkAllAsRead)

	// Запуск сервера
	log.Println("Starting Core Service on :8080...")
	if err := r.Run(":8080"); err != nil {
		log.Fatalf("failed to run server: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
