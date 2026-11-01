package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
)

var (
	ErrVideoNotOwned       = errors.New("video not owned by student")
	ErrCoachNotFound       = errors.New("coach not found")
	ErrVideoNotReady       = errors.New("video not ready for analysis")
	ErrOrderExists         = errors.New("order already exists for this video and coach")
	ErrInvalidAmount       = errors.New("invalid amount")
	ErrPaymentFailed       = errors.New("payment failed")
	ErrOrderNotFound       = errors.New("order not found")
	ErrForbidden           = errors.New("forbidden")
	ErrClipNotFound        = errors.New("clip not found")
	ErrClipCommentNotFound = errors.New("clip comment not found")
	ErrEmptyComment        = errors.New("comment text is empty")
	ErrInvalidAnnotation   = errors.New("invalid annotation payload")
)

type OrderService interface {
	CreateOrder(ctx context.Context, studentID int, dto models.CreateOrderDTO) (*models.OrderResponse, error)
	GetOrder(ctx context.Context, orderID, userID int) (*models.Order, error)
	GetMyOrders(ctx context.Context, studentID int) ([]*models.Order, error)
	GetCoachOrders(ctx context.Context, coachID int) ([]*models.Order, error)
	HandlePaymentSuccess(ctx context.Context, orderID int, paymentID string) error
	HandlePaymentFailed(ctx context.Context, orderID int) error
	GetPaymentURL(orderID int, amount float64, description, returnURL string) (string, error)
	// Coach Dashboard
	GetCoachOrderDetail(ctx context.Context, coachID, orderID int) (*models.CoachOrderDetail, error)
	UpdateOrderStatusByCoach(ctx context.Context, coachID, orderID int, status models.OrderStatus) error
	UploadAnalysis(ctx context.Context, coachID, orderID int, dto models.CoachUploadAnalysisDTO) error
	// Student Analysis View
	GetStudentOrderDetail(ctx context.Context, studentID, orderID int) (*models.CoachOrderDetail, error)
	// Per-clip comments
	CreateClipComment(ctx context.Context, coachID, orderID int, clipID int64, dto models.CreateClipCommentDTO) (*models.ClipComment, error)
	GetCoachClipComments(ctx context.Context, coachID, orderID int, clipID int64) ([]*models.ClipComment, error)
	GetStudentClipComments(ctx context.Context, studentID, orderID int, clipID int64) ([]*models.ClipComment, error)
	UpdateClipComment(ctx context.Context, coachID, orderID int, clipID, commentID int64, dto models.UpdateClipCommentDTO) error
	DeleteClipComment(ctx context.Context, coachID, orderID int, clipID, commentID int64) error
}

type orderService struct {
	orderRepo       repository.OrderRepository
	videoRepo       repository.VideoRepository
	userRepo        repository.UserRepository
	commentRepo     repository.ClipCommentRepository
	notificationSvc NotificationService
	videoSvc        VideoService
}

func NewOrderService(
	orderRepo repository.OrderRepository,
	videoRepo repository.VideoRepository,
	userRepo repository.UserRepository,
	notificationSvc NotificationService,
	videoSvc VideoService,
	commentRepo repository.ClipCommentRepository,
) OrderService {
	return &orderService{
		orderRepo:       orderRepo,
		videoRepo:       videoRepo,
		userRepo:        userRepo,
		commentRepo:     commentRepo,
		notificationSvc: notificationSvc,
		videoSvc:        videoSvc,
	}
}

func (s *orderService) CreateOrder(ctx context.Context, studentID int, dto models.CreateOrderDTO) (*models.OrderResponse, error) {
	video, err := s.videoRepo.FindByID(ctx, dto.VideoID)
	if err != nil {
		return nil, repository.ErrVideoNotFound
	}
	if video.OwnerID != studentID {
		return nil, ErrVideoNotOwned
	}
	// Allow PENDING videos - they will be processed after payment
	if video.Status != "COMPLETED" && video.Status != "PENDING" {
		return nil, ErrVideoNotReady
	}

	coach, err := s.userRepo.FindByID(ctx, dto.CoachID)
	if err != nil {
		return nil, ErrCoachNotFound
	}
	if coach.Role != "COACH" || coach.Status != models.UserStatusActive {
		return nil, ErrCoachNotFound
	}

	coachProfile, err := s.userRepo.GetCoachProfile(ctx, dto.CoachID)
	if err != nil {
		return nil, ErrCoachNotFound
	}
	if coachProfile.HourlyRate <= 0 {
		return nil, ErrInvalidAmount
	}

	existingOrders, err := s.orderRepo.GetByStudentID(ctx, studentID)
	if err == nil {
		for _, o := range existingOrders {
			if o.VideoID == dto.VideoID && o.CoachID == dto.CoachID && o.Status != models.OrderStatusCancelled {
				return nil, ErrOrderExists
			}
		}
	}

	amount := coachProfile.HourlyRate
	order := &models.Order{
		StudentID:       studentID,
		CoachID:         dto.CoachID,
		VideoID:         dto.VideoID,
		Status:          models.OrderStatusDraft,
		Amount:          amount,
		PaymentProvider: "yookassa",
	}

	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, err
	}

	// Notify order created
	_ = s.notificationSvc.NotifyOrderCreated(ctx, order.ID, studentID, dto.CoachID)

	paymentURL, err := s.GetPaymentURL(order.ID, amount, fmt.Sprintf("Разбор видео #%d тренером %s %s", dto.VideoID, coach.FirstName, coach.LastName), "")
	if err != nil {
		return nil, err
	}

	order.Status = models.OrderStatusPendingPay
	if err := s.orderRepo.UpdateStatus(ctx, order.ID, order.Status, "", "yookassa"); err != nil {
		return nil, err
	}

	return &models.OrderResponse{
		Order:      order,
		PaymentURL: paymentURL,
	}, nil
}

func (s *orderService) GetOrder(ctx context.Context, orderID, userID int) (*models.Order, error) {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		if err == repository.ErrOrderNotFound {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	if order.StudentID != userID {
		return nil, ErrOrderNotFound
	}
	return order, nil
}

func (s *orderService) GetMyOrders(ctx context.Context, studentID int) ([]*models.Order, error) {
	return s.orderRepo.GetByStudentID(ctx, studentID)
}

func (s *orderService) GetCoachOrders(ctx context.Context, coachID int) ([]*models.Order, error) {
	return s.orderRepo.GetByCoachID(ctx, coachID)
}

func (s *orderService) HandlePaymentSuccess(ctx context.Context, orderID int, paymentID string) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	if err := s.orderRepo.UpdateStatus(ctx, orderID, models.OrderStatusPaid, paymentID, "yookassa"); err != nil {
		return err
	}

	// Trigger video processing after successful payment
	if err := s.videoSvc.TriggerProcessing(ctx, order.VideoID, orderID); err != nil {
		fmt.Printf("ERROR: Failed to trigger video processing for order %d: %v\n", orderID, err)
		// Don't fail the payment, just log the error
	}

	// Notify payment success
	_ = s.notificationSvc.NotifyOrderPaid(ctx, orderID, order.StudentID, order.CoachID)
	return nil
}

func (s *orderService) HandlePaymentFailed(ctx context.Context, orderID int) error {
	return s.orderRepo.UpdateStatus(ctx, orderID, models.OrderStatusCancelled, "", "yookassa")
}

func (s *orderService) GetPaymentURL(orderID int, amount float64, description, returnURL string) (string, error) {
	shopID := os.Getenv("YOOKASSA_SHOP_ID")
	secretKey := os.Getenv("YOOKASSA_SECRET_KEY")
	if shopID == "" || secretKey == "" {
		// Dev mode: return mock payment URL
		baseURL := "https://yoomoney.ru/api-pages/v2/payment"
		params := url.Values{}
		params.Set("shopId", "dev-shop-id")
		params.Set("sum", fmt.Sprintf("%.2f", amount))
		params.Set("currency", "RUB")
		params.Set("description", description)
		params.Set("paymentType", "AC")
		params.Set("orderNumber", fmt.Sprintf("%d", orderID))
		if returnURL != "" {
			params.Set("returnUrl", returnURL)
		}
		params.Set("quickpayForm", "shop")
		return baseURL + "?" + params.Encode(), nil
	}

	baseURL := "https://yoomoney.ru/api-pages/v2/payment"
	params := url.Values{}
	params.Set("shopId", shopID)
	params.Set("sum", fmt.Sprintf("%.2f", amount))
	params.Set("currency", "RUB")
	params.Set("description", description)
	params.Set("paymentType", "AC")
	params.Set("orderNumber", fmt.Sprintf("%d", orderID))
	if returnURL != "" {
		params.Set("returnUrl", returnURL)
	}
	params.Set("quickpayForm", "shop")

	return baseURL + "?" + params.Encode(), nil
}

func (s *orderService) GetCoachOrderDetail(ctx context.Context, coachID, orderID int) (*models.CoachOrderDetail, error) {
	detail, err := s.orderRepo.GetCoachOrderDetail(ctx, coachID, orderID)
	if err != nil {
		return nil, err
	}
	s.attachClips(ctx, detail)
	return detail, nil
}

func (s *orderService) GetStudentOrderDetail(ctx context.Context, studentID, orderID int) (*models.CoachOrderDetail, error) {
	detail, err := s.orderRepo.GetCoachOrderDetail(ctx, 0, orderID) // coachID=0 means no coach filter
	if err != nil {
		return nil, err
	}
	if detail.StudentID != studentID {
		return nil, repository.ErrOrderNotFound
	}
	s.attachClips(ctx, detail)
	return detail, nil
}

// attachClips подгружает нарезанные клипы исходного видео (не критично при ошибке)
func (s *orderService) attachClips(ctx context.Context, detail *models.CoachOrderDetail) {
	if detail == nil {
		return
	}
	clips, err := s.videoRepo.FindClipsByVideoID(ctx, detail.VideoID)
	if err == nil {
		detail.Clips = clips
	}
}

func (s *orderService) UpdateOrderStatusByCoach(ctx context.Context, coachID, orderID int, status models.OrderStatus) error {
	if err := s.orderRepo.UpdateOrderStatusByCoach(ctx, coachID, orderID, status); err != nil {
		return err
	}

	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	switch status {
	case models.OrderStatusProcessing:
		_ = s.notificationSvc.NotifyOrderProcessing(ctx, orderID, order.StudentID)
	case models.OrderStatusCompleted:
		_ = s.notificationSvc.NotifyOrderCompleted(ctx, orderID, order.StudentID)
	}

	return nil
}

func (s *orderService) UploadAnalysis(ctx context.Context, coachID, orderID int, dto models.CoachUploadAnalysisDTO) error {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	if err := s.orderRepo.UploadAnalysis(ctx, coachID, orderID, dto); err != nil {
		return err
	}

	// Notify student that analysis is completed
	_ = s.notificationSvc.NotifyOrderCompleted(ctx, orderID, order.StudentID)
	return nil
}

func (s *orderService) CreateClipComment(ctx context.Context, coachID, orderID int, clipID int64, dto models.CreateClipCommentDTO) (*models.ClipComment, error) {
	if _, err := s.verifyCoachClip(ctx, coachID, orderID, clipID); err != nil {
		return nil, err
	}

	commentType := strings.ToLower(strings.TrimSpace(dto.Type))
	if commentType == "" {
		commentType = "text"
	}

	text := strings.TrimSpace(dto.Text)
	var payload json.RawMessage

	switch commentType {
	case "text":
		if text == "" {
			return nil, ErrEmptyComment
		}
	case "annotation":
		validated, err := validateAnnotationPayload(dto.Payload)
		if err != nil {
			return nil, err
		}
		payload = validated
		if text == "" {
			text = "Разметка"
		}
	default:
		return nil, ErrInvalidAnnotation
	}

	timeSeconds := dto.TimeSeconds
	if timeSeconds < 0 {
		timeSeconds = 0
	}

	comment := &models.ClipComment{
		ClipID:      clipID,
		CoachID:     coachID,
		TimeSeconds: timeSeconds,
		Text:        text,
		Type:        commentType,
		Payload:     payload,
	}
	if err := s.commentRepo.CreateClipComment(ctx, comment); err != nil {
		return nil, err
	}
	return comment, nil
}

func (s *orderService) GetCoachClipComments(ctx context.Context, coachID, orderID int, clipID int64) ([]*models.ClipComment, error) {
	if _, err := s.verifyCoachClip(ctx, coachID, orderID, clipID); err != nil {
		return nil, err
	}
	return s.commentRepo.GetCommentsByClipID(ctx, clipID)
}

func (s *orderService) GetStudentClipComments(ctx context.Context, studentID, orderID int, clipID int64) ([]*models.ClipComment, error) {
	if _, err := s.verifyStudentClip(ctx, studentID, orderID, clipID); err != nil {
		return nil, err
	}
	return s.commentRepo.GetCommentsByClipID(ctx, clipID)
}

func (s *orderService) UpdateClipComment(ctx context.Context, coachID, orderID int, clipID, commentID int64, dto models.UpdateClipCommentDTO) error {
	if _, err := s.verifyCoachClip(ctx, coachID, orderID, clipID); err != nil {
		return err
	}

	comment, err := s.commentRepo.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, repository.ErrClipCommentNotFound) {
			return ErrClipCommentNotFound
		}
		return err
	}
	if comment.ClipID != clipID {
		return ErrClipCommentNotFound
	}
	if comment.CoachID != coachID {
		return ErrForbidden
	}

	text := strings.TrimSpace(dto.Text)
	if text == "" {
		return ErrEmptyComment
	}

	if err := s.commentRepo.UpdateClipComment(ctx, commentID, coachID, text); err != nil {
		if errors.Is(err, repository.ErrClipCommentNotFound) {
			return ErrClipCommentNotFound
		}
		return err
	}
	return nil
}

func (s *orderService) DeleteClipComment(ctx context.Context, coachID, orderID int, clipID, commentID int64) error {
	if _, err := s.verifyCoachClip(ctx, coachID, orderID, clipID); err != nil {
		return err
	}

	comment, err := s.commentRepo.GetCommentByID(ctx, commentID)
	if err != nil {
		if errors.Is(err, repository.ErrClipCommentNotFound) {
			return ErrClipCommentNotFound
		}
		return err
	}
	if comment.ClipID != clipID {
		return ErrClipCommentNotFound
	}
	if comment.CoachID != coachID {
		return ErrForbidden
	}

	if err := s.commentRepo.DeleteClipComment(ctx, commentID, coachID); err != nil {
		if errors.Is(err, repository.ErrClipCommentNotFound) {
			return ErrClipCommentNotFound
		}
		return err
	}
	return nil
}

func (s *orderService) verifyCoachClip(ctx context.Context, coachID, orderID int, clipID int64) (*models.Order, error) {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	if order.CoachID != coachID {
		return nil, ErrForbidden
	}
	if err := s.checkClipBelongsToOrder(ctx, order, clipID); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *orderService) verifyStudentClip(ctx context.Context, studentID, orderID int, clipID int64) (*models.Order, error) {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		if errors.Is(err, repository.ErrOrderNotFound) {
			return nil, ErrOrderNotFound
		}
		return nil, err
	}
	if order.StudentID != studentID {
		return nil, ErrForbidden
	}
	if err := s.checkClipBelongsToOrder(ctx, order, clipID); err != nil {
		return nil, err
	}
	return order, nil
}

func (s *orderService) checkClipBelongsToOrder(ctx context.Context, order *models.Order, clipID int64) error {
	clip, err := s.videoRepo.FindClipByID(ctx, int(clipID))
	if err != nil {
		return ErrClipNotFound
	}
	if clip.ParentVideoID != order.VideoID {
		return ErrClipNotFound
	}
	return nil
}

const (
	maxAnnotationItems   = 200
	maxAnnotationBytes   = 64 * 1024
	maxAnnotationTextLen = 500
	maxAnnotationWidth   = 0.5
)

// validateAnnotationPayload проверяет структуру разметки и нормализует её для хранения.
func validateAnnotationPayload(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || len(raw) > maxAnnotationBytes {
		return nil, ErrInvalidAnnotation
	}

	var payload models.AnnotationPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, ErrInvalidAnnotation
	}
	if len(payload.Items) == 0 || len(payload.Items) > maxAnnotationItems {
		return nil, ErrInvalidAnnotation
	}

	for _, item := range payload.Items {
		if item.Width < 0 || item.Width > maxAnnotationWidth {
			return nil, ErrInvalidAnnotation
		}
		switch item.Tool {
		case "arrow", "rect":
			if !validPoint(item.From) || !validPoint(item.To) {
				return nil, ErrInvalidAnnotation
			}
		case "free":
			if len(item.Points) < 2 {
				return nil, ErrInvalidAnnotation
			}
			for _, p := range item.Points {
				if !validPoint(p) {
					return nil, ErrInvalidAnnotation
				}
			}
		case "text":
			if !validPoint(item.At) || strings.TrimSpace(item.Text) == "" || len(item.Text) > maxAnnotationTextLen {
				return nil, ErrInvalidAnnotation
			}
		default:
			return nil, ErrInvalidAnnotation
		}
	}

	normalized, err := json.Marshal(payload)
	if err != nil {
		return nil, ErrInvalidAnnotation
	}
	return normalized, nil
}

func validPoint(p []float64) bool {
	if len(p) != 2 {
		return false
	}
	return p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1
}
