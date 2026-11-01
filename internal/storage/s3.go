package storage

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type StorageService interface {
	GeneratePresignedURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error)
	GeneratePresignedGetURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error)
	HeadObject(ctx context.Context, objectKey string) (size int64, contentType string, err error)
	DeleteObject(ctx context.Context, objectKey string) error
	EnsureBucket(ctx context.Context) error
}

type s3Service struct {
	apiClient  *s3.Client
	presigner  *s3.PresignClient
	bucketName string
}

func NewS3Service(ctx context.Context, bucketName string) (StorageService, error) {
	accessKey := getEnv("MINIO_ACCESS_KEY", "minioadmin")
	secretKey := getEnv("MINIO_SECRET_KEY", "minioadmin123")
	publicEndpoint := getEnv("MINIO_PUBLIC_ENDPOINT", "http://localhost:9000")
	internalEndpoint := getEnv("MINIO_INTERNAL_ENDPOINT", publicEndpoint)
	region := getEnv("MINIO_REGION", "us-east-1")

	apiClient, err := newClient(ctx, internalEndpoint, accessKey, secretKey, region)
	if err != nil {
		return nil, err
	}
	presignClient, err := newClient(ctx, publicEndpoint, accessKey, secretKey, region)
	if err != nil {
		return nil, err
	}

	return &s3Service{
		apiClient:  apiClient,
		presigner:  s3.NewPresignClient(presignClient),
		bucketName: bucketName,
	}, nil
}

func newClient(ctx context.Context, endpoint, accessKey, secretKey, region string) (*s3.Client, error) {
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

	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true
	}), nil
}

func (s *s3Service) GeneratePresignedURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error) {
	request, err := s.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return "", err
	}
	return request.URL, nil
}

func (s *s3Service) GeneratePresignedGetURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error) {
	request, err := s.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return "", err
	}
	return request.URL, nil
}

func (s *s3Service) HeadObject(ctx context.Context, objectKey string) (int64, string, error) {
	result, err := s.apiClient.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return 0, "", err
	}
	return aws.ToInt64(result.ContentLength), aws.ToString(result.ContentType), nil
}

func (s *s3Service) DeleteObject(ctx context.Context, objectKey string) error {
	_, err := s.apiClient.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(objectKey),
	})
	return err
}

func (s *s3Service) EnsureBucket(ctx context.Context) error {
	_, err := s.apiClient.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.bucketName),
	})
	if err == nil {
		return nil
	}
	_, createErr := s.apiClient.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket: aws.String(s.bucketName),
	})
	return createErr
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
