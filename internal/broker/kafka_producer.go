package broker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/segmentio/kafka-go"
)

// Структура события, которое мы будем отправлять в топик
type VideoAnalysisEvent struct {
	VideoID int    `json:"video_id"`
	S3Key   string `json:"s3_key"`
	OwnerID int    `json:"owner_id"`
	OrderID int    `json:"order_id,omitempty"`
}

type EventProducer interface {
	PublishVideoReadyEvent(ctx context.Context, event VideoAnalysisEvent) error
}

type kafkaProducer struct {
	writer *kafka.Writer
}

func NewKafkaProducer(brokerURL, topic string) EventProducer {
	w := &kafka.Writer{
		Addr:                   kafka.TCP(brokerURL),
		Topic:                  topic,
		Balancer:               &kafka.LeastBytes{}, // Стратегия распределения по партициям
		AllowAutoTopicCreation: true,
	}

	return &kafkaProducer{writer: w}
}

func (k *kafkaProducer) PublishVideoReadyEvent(ctx context.Context, event VideoAnalysisEvent) error {
	// Сериализуем структуру в JSON
	bytes, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	// Отправляем сообщение
	err = k.writer.WriteMessages(ctx,
		kafka.Message{
			// В качестве ключа используем VideoID, чтобы все события
			// одного видео попадали в одну и ту же партицию
			Key:   []byte(fmt.Sprintf("%d", event.VideoID)),
			Value: bytes,
		},
	)
	if err != nil {
		return fmt.Errorf("failed to write message to kafka: %w", err)
	}

	return nil
}
