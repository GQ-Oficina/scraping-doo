package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const maxImageBytes = 25 << 20 // 25 MiB safeguard per image download.

// S3Config holds configuration for connecting to AWS S3 or S3-compatible object storage.
type S3Config struct {
	Bucket          string
	Region          string
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	PublicBaseURL   string
	PathStyle       bool
	HTTPTimeout     time.Duration
}

// S3ImageStorage downloads images from source URLs and uploads them to S3.
type S3ImageStorage struct {
	client        *s3.Client
	httpClient    *http.Client
	bucket        string
	region        string
	publicBaseURL string
}

// NewS3ImageStorage builds an S3ImageStorage client from S3Config.
func NewS3ImageStorage(ctx context.Context, cfg S3Config) (*S3ImageStorage, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("s3 bucket is required")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.HTTPTimeout <= 0 {
		cfg.HTTPTimeout = 30 * time.Second
	}

	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.Region),
	}
	if cfg.AccessKeyID != "" && cfg.SecretAccessKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		))
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		o.UsePathStyle = cfg.PathStyle
	})

	return &S3ImageStorage{
		client:        client,
		httpClient:    &http.Client{Timeout: cfg.HTTPTimeout},
		bucket:        cfg.Bucket,
		region:        cfg.Region,
		publicBaseURL: strings.TrimRight(cfg.PublicBaseURL, "/"),
	}, nil
}

// UploadFromURL downloads sourceURL and uploads the payload under keyPrefix in S3, returning its public URL.
func (s *S3ImageStorage) UploadFromURL(ctx context.Context, sourceURL string, keyPrefix string) (string, error) {
	data, contentType, err := s.download(ctx, sourceURL)
	if err != nil {
		return "", err
	}

	key := buildObjectKey(keyPrefix, sourceURL, contentType)
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", fmt.Errorf("put object %s: %w", key, err)
	}

	return s.objectURL(key), nil
}

func (s *S3ImageStorage) download(ctx context.Context, sourceURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("create image request %s: %w", sourceURL, err)
	}
	req.Header.Set("User-Agent", "ScrappyDooBot/1.0")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("download image %s: %w", sourceURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("unexpected status %d downloading image %s", resp.StatusCode, sourceURL)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read image body %s: %w", sourceURL, err)
	}
	if len(data) > maxImageBytes {
		return nil, "", fmt.Errorf("image %s exceeds %d byte limit", sourceURL, maxImageBytes)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	if idx := strings.Index(contentType, ";"); idx != -1 {
		contentType = strings.TrimSpace(contentType[:idx])
	}
	return data, contentType, nil
}

func (s *S3ImageStorage) objectURL(key string) string {
	if s.publicBaseURL != "" {
		return s.publicBaseURL + "/" + key
	}
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucket, s.region, key)
}

func buildObjectKey(prefix, sourceURL, contentType string) string {
	sum := sha256.Sum256([]byte(sourceURL))
	hash := hex.EncodeToString(sum[:12])
	ext := extensionFromContentType(contentType, sourceURL)
	cleanPrefix := strings.Trim(prefix, "/")
	if cleanPrefix == "" {
		return hash + ext
	}
	return path.Join(cleanPrefix, hash+ext)
}

func extensionFromContentType(contentType, sourceURL string) string {
	switch strings.ToLower(contentType) {
	case "image/webp":
		return ".webp"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	}
	ext := strings.ToLower(path.Ext(sourceURL))
	if len(ext) > 1 && len(ext) <= 5 {
		return ext
	}
	return ".jpg"
}

// PassthroughStorage returns the original image URL untouched for local dry-runs without S3.
type PassthroughStorage struct{}

// UploadFromURL returns sourceURL as-is without external network calls.
func (PassthroughStorage) UploadFromURL(_ context.Context, sourceURL string, _ string) (string, error) {
	return sourceURL, nil
}
