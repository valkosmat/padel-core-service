package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"

	"padel-core-service/internal/models"
	"padel-core-service/internal/repository"
)

var (
	ErrVideoNotOwned    = errors.New("video not owned by student")
	ErrCoachNotFound    = errors.New("coach not found")
	ErrVideoNotReady    = errors.New("video not ready for analysis")
	ErrOrderExists      = errors.New("order already exists for this video and coach")
	ErrInvalidAmount    = errors.New("invalid amount")
	ErrPaymentFailed    = errors.New("payment failed")
	ErrOrderNotFound    = errors.New("order not found")
)

type OrderService interface {
	CreateOrder(ctx context.Context, studentID int, dto models.CreateOrderDTO) (*models.OrderResponse, error)
	GetOrder(ctx context.Context, orderID, userID int) (*models.Order, error)
	GetMyOrders(ctx context.Context, studentID int) ([]*models.Order, error)
	GetCoachOrders(ctx context.Context, coachID int) ([]*models.Order, error)
	HandlePaymentSuccess(ctx context.Context, orderID int, paymentID string) error
	HandlePaymentFailed(ctx context.Context, orderID int) error
	GetPaymentURL(orderID int, amount float64, description, returnURL string) (string, error)
}

type orderService struct {
	orderRepo   repository.OrderRepository
	videoRepo   repository.VideoRepository
	userRepo    repository.UserRepository
	coachRepo   repository.UserRepository
}

func NewOrderService(
	orderRepo repository.OrderRepository,
	videoRepo repository.VideoRepository,
	userRepo repository.UserRepository,
) OrderService {
	return &orderService{
		orderRepo: orderRepo,
		videoRepo: videoRepo,
		userRepo:  userRepo,
	}
}

func (s *orderService) CreateOrder(ctx context.Context, studentID int, dto models.CreateOrderDTO) (*models.OrderResponse, error) {
	video, err := s.videoRepo.FindByID(ctx, dto.VideoID)
	if err != nil {
		return nil, repository.ErrVideoNotFound
	}
	if err != nil {
		return nil, err
	}
	if video.OwnerID != studentID {
		return nil, ErrVideoNotOwned
	}
	if video.Status != "COMPLETED" {
		return nil, ErrVideoNotReady
	}

	coach, err := s.userRepo.FindByID(ctx, dto.CoachID)
	if err != nil {
		return nil, ErrCoachNotFound
	}
	if coach.Role != "COACH" {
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
		StudentID:      studentID,
		CoachID:        dto.CoachID,
		VideoID:        dto.VideoID,
		Status:         models.OrderStatusDraft,
		Amount:         amount,
		PaymentProvider: "yookassa",
	}

	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, err
	}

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
	return s.orderRepo.UpdateStatus(ctx, orderID, models.OrderStatusPaid, paymentID, "yookassa")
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