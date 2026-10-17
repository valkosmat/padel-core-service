package models

import "time"

type OrderStatus string

const (
	OrderStatusDraft      OrderStatus = "DRAFT"
	OrderStatusPendingPay OrderStatus = "PENDING_PAYMENT"
	OrderStatusPaid       OrderStatus = "PAID"
	OrderStatusProcessing OrderStatus = "PROCESSING"
	OrderStatusCompleted  OrderStatus = "COMPLETED"
	OrderStatusCancelled  OrderStatus = "CANCELLED"
	OrderStatusRefunded   OrderStatus = "REFUNDED"
)

type Order struct {
	ID                 int         `json:"id"`
	StudentID          int         `json:"student_id"`
	CoachID            int         `json:"coach_id"`
	VideoID            int         `json:"video_id"`
	Status             OrderStatus `json:"status"`
	Amount             float64     `json:"amount"`
	PaymentID          string      `json:"payment_id,omitempty"`
	PaymentProvider    string      `json:"payment_provider,omitempty"`
	AnalysisText       string      `json:"analysis_text,omitempty"`
	AnalysisVideoS3Key string      `json:"analysis_video_s3_key,omitempty"`
	CompletedAt        *time.Time  `json:"completed_at,omitempty"`
	CreatedAt          time.Time   `json:"created_at"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

type CreateOrderDTO struct {
	CoachID int `json:"coach_id" binding:"required"`
	VideoID int `json:"video_id" binding:"required"`
}

type OrderResponse struct {
	Order      *Order `json:"order"`
	PaymentURL string `json:"payment_url,omitempty"`
}

type PaymentWebhookDTO struct {
	Event  string `json:"event"`
	Object struct {
		ID          string  `json:"id"`
		Status      string  `json:"status"`
		Amount      float64 `json:"amount.value"`
		Currency    string  `json:"amount.currency"`
		Description string  `json:"description"`
		Metadata    struct {
			OrderID string `json:"order_id"`
		} `json:"metadata"`
	} `json:"object"`
}

// Coach Dashboard DTOs
type CoachUpdateOrderStatusDTO struct {
	Status OrderStatus `json:"status" binding:"required,oneof=PROCESSING COMPLETED CANCELLED"`
}

type CoachUploadAnalysisDTO struct {
	AnalysisText       string `json:"analysis_text"`
	AnalysisVideoS3Key string `json:"analysis_video_s3_key"`
}

type CoachOrderDetail struct {
	*Order
	StudentName   string       `json:"student_name"`
	StudentEmail  string       `json:"student_email"`
	VideoS3Key    string       `json:"video_s3_key"`
	VideoDuration int          `json:"video_duration"`
	Clips         []*VideoClip `json:"clips"`
}
