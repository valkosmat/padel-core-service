package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"padel-core-service/db"
	"padel-core-service/internal/broker"
	"padel-core-service/internal/config"
	"padel-core-service/internal/email"
	"padel-core-service/internal/handler"
	"padel-core-service/internal/middleware"
	"padel-core-service/internal/repository"
	"padel-core-service/internal/service"
	"padel-core-service/internal/storage"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	// Инициализируем БД и, при необходимости, накатываем миграции
	database, err := db.InitDBWithOptions(cfg.DatabaseDSN, cfg.AutoMigrate)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	defer database.Close()

	s3Service, err := storage.NewS3Service(context.Background(), cfg.VideoBucket)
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
	userService := service.NewUserService(userRepo)
	userHandler := handler.NewUserHandler(userService)

	if err := service.BootstrapAdmin(context.Background(), userRepo, cfg.AdminBootstrapEmail, cfg.AdminBootstrapPassword); err != nil {
		log.Printf("admin bootstrap failed: %v", err)
	}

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

	docsStorage, err := storage.NewS3Service(context.Background(), cfg.CoachDocsBucket)
	if err != nil {
		log.Fatalf("Failed to initialize coach docs storage: %v", err)
	}
	if err := docsStorage.EnsureBucket(context.Background()); err != nil {
		log.Printf("warning: failed to ensure coach docs bucket: %v", err)
	}

	onboardingRepo := repository.NewCoachOnboardingRepository(database)
	onboardingService := service.NewCoachOnboardingService(
		onboardingRepo,
		userRepo,
		docsStorage,
		cfg.PublicBaseURL,
		cfg.InviteTTLHours,
		cfg.ConsentVersion,
		cfg.CoachDocsMaxFiles,
		cfg.CoachDocsMaxBytes,
	)
	onboardingHandler := handler.NewCoachOnboardingHandler(onboardingService)

	emailSender, err := email.NewSender(email.Config{
		Mode: cfg.EmailMode,
		Host: cfg.SMTPHost,
		Port: cfg.SMTPPort,
		User: cfg.SMTPUser,
		Pass: cfg.SMTPPass,
		From: cfg.SMTPFrom,
		TLS:  cfg.SMTPTLS,
	})
	if err != nil {
		log.Fatalf("failed to initialize email sender: %v", err)
	}
	if cfg.EmailWorkers {
		service.NewEmailOutboxService(onboardingRepo, emailSender).Start(context.Background())
	}

	r := gin.Default()

	// 2. Регистрируем эндпоинт
	api := r.Group("/api/v1")
	{
		api.POST("/register", userHandler.Register)
		api.POST("/login", userHandler.Login)
		api.POST("/coach-applications", onboardingHandler.CreateApplication)
		api.GET("/coach-applications/:token", onboardingHandler.GetApplication)
		api.POST("/coach-applications/:token/withdraw", onboardingHandler.Withdraw)
		api.POST("/coach-applications/:token/reapply", onboardingHandler.Reapply)
		api.POST("/coach-applications/:token/documents/presign", onboardingHandler.PresignDocument)
		api.POST("/coach-applications/:token/documents/confirm", onboardingHandler.ConfirmDocument)
		api.POST("/coach-invites/accept", onboardingHandler.AcceptInvite)
	}

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/health/ready", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := database.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not ready", "error": "database unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	protectedAPI := r.Group("/api/v1")
	protectedAPI.Use(middleware.RequireAuth())
	protectedAPI.Use(middleware.RequireActiveUser(userRepo))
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

	adminAPI := protectedAPI.Group("/admin")
	adminAPI.Use(middleware.RequireRole("ADMIN"))
	{
		adminAPI.GET("/coach-applications", onboardingHandler.ListApplications)
		adminAPI.GET("/coach-applications/:id", onboardingHandler.GetApplicationDetail)
		adminAPI.PATCH("/coach-applications/:id", onboardingHandler.UpdateApplication)
		adminAPI.POST("/coach-applications/:id/approve", onboardingHandler.Approve)
		adminAPI.POST("/coach-applications/:id/reject", onboardingHandler.Reject)
		adminAPI.POST("/coach-applications/:id/invite/resend", onboardingHandler.ResendInvite)
		adminAPI.POST("/coach-applications/:id/invite/revoke", onboardingHandler.RevokeInvite)
		adminAPI.GET("/coach-applications/:id/documents/:docId/url", onboardingHandler.GetDocumentURL)
		adminAPI.GET("/coaches", onboardingHandler.ListCoaches)
		adminAPI.PATCH("/coaches/:id/status", onboardingHandler.UpdateCoachStatus)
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
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Println("Starting Core Service on :8080...")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("failed to run server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Core Service...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("core service shutdown error: %v", err)
	}
}
