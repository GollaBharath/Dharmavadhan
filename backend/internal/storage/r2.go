package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
)

// R2Client handles audio uploads to Cloudflare R2 (S3-compatible).
type R2Client struct {
	s3     *s3.Client
	bucket string
	// Public base URL for serving audio files
	publicBaseURL string
}

// NewR2Client initialises the R2 client using S3-compatible SDK.
func NewR2Client(ctx context.Context, accountID, accessKey, secretKey, bucket, endpoint string) (*R2Client, error) {
	if accountID == "" || accessKey == "" {
		slog.Warn("R2 credentials not set — audio upload will be disabled")
		return &R2Client{bucket: bucket}, nil
	}

	cfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion("auto"),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
		),
		awsconfig.WithBaseEndpoint(endpoint),
	)
	if err != nil {
		return nil, fmt.Errorf("r2: load config: %w", err)
	}

	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true // R2 requires path-style access
	})

	slog.Info("R2 client initialised", "bucket", bucket)
	return &R2Client{
		s3:            client,
		bucket:        bucket,
		publicBaseURL: fmt.Sprintf("https://%s.r2.cloudflarestorage.com/%s", accountID, bucket),
	}, nil
}

// UploadAudio takes base64-encoded WAV audio and uploads it to R2.
// Returns the public URL for the uploaded file.
func (r *R2Client) UploadAudio(ctx context.Context, base64Audio, sessionID string) (string, error) {
	if r.s3 == nil || base64Audio == "" {
		return "", nil // R2 not configured or no audio
	}

	// Decode base64 audio
	audioBytes, err := base64.StdEncoding.DecodeString(base64Audio)
	if err != nil {
		return "", fmt.Errorf("r2: decode audio: %w", err)
	}

	// Generate unique key
	key := fmt.Sprintf("audio/%s/%s.wav", sessionID, uuid.New().String())

	_, err = r.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(r.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(audioBytes),
		ContentType: aws.String("audio/wav"),
		// Set content to expire after 7 days (R2 lifecycle policy handles deletion)
	})
	if err != nil {
		return "", fmt.Errorf("r2: upload: %w", err)
	}

	url := fmt.Sprintf("%s/%s", r.publicBaseURL, key)
	slog.Info("Audio uploaded to R2", "key", key, "size_kb", len(audioBytes)/1024)
	return url, nil
}

// GeneratePresignedURL generates a temporary URL for private audio access.
func (r *R2Client) GeneratePresignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if r.s3 == nil {
		return "", nil
	}

	presigner := s3.NewPresignClient(r.s3)
	req, err := presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(r.bucket),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("r2: presign: %w", err)
	}

	return req.URL, nil
}
