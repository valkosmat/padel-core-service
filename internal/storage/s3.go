package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type StorageService interface {
	GeneratePresignedURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error)
}

type s3Service struct {
	client     *s3.PresignClient
	bucketName string
}

func NewS3Service(ctx context.Context, bucketName string) (StorageService, error) {
	// В продакшене эти значения должны браться из os.Getenv()
	accessKey := "minioadmin"
	secretKey := "minioadmin123"
	endpoint := "http://localhost:9000" // Адрес нашего MinIO
	region := "us-east-1"               // MinIO требует указать любой валидный регион AWS

	// Настраиваем AWS SDK для работы с кастомным endpoint (MinIO)
	customResolver := aws.EndpointResolverWithOptionsFunc(func(service, region string, options ...interface{}) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL:           endpoint,
			SigningRegion: region,
		}, nil
	})

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithEndpointResolverWithOptions(customResolver),
	)
	if err != nil {
		return nil, fmt.Errorf("unable to load SDK config: %v", err)
	}

	// Для MinIO обязательно нужно включить UsePathStyle
	s3Client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true
	})

	presignClient := s3.NewPresignClient(s3Client)

	return &s3Service{
		client:     presignClient,
		bucketName: bucketName,
	}, nil
}

func (s *s3Service) GeneratePresignedURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error) {
	request, err := s.client.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(lifetime))

	if err != nil {
		return "", err
	}

	return request.URL, nil
}
