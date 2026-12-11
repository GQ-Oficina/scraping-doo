package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/fetcher"
	httpadapter "github.com/gqsoftware/scrappy-doo/internal/adapters/http"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/parser"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/repository"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/storage"
	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := loadDotEnv(".env"); err != nil {
		logger.Warn("failed to load .env file", "error", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		logger.Error("DATABASE_URL is required")
		os.Exit(1)
	}

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		logger.Error("failed to create postgres pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Error("failed to ping postgres", "error", err)
		os.Exit(1)
	}

	htmlFetcher := buildFetcher(logger)
	imgStorage, err := buildStorage(ctx, logger)
	if err != nil {
		logger.Error("failed to initialize image storage", "error", err)
		os.Exit(1)
	}

	siteParser := parser.NewMyRealtyParser()
	productRepo := repository.NewPostgresProductRepository(pool)
	jobStore := repository.NewMemoryJobStore()

	svc := application.NewScrapeService(
		ctx,
		htmlFetcher,
		siteParser,
		imgStorage,
		productRepo,
		jobStore,
		logger,
		application.ServiceConfig{
			ItemConcurrency:  envInt("ITEM_CONCURRENCY", 4),
			ImageConcurrency: envInt("IMAGE_CONCURRENCY", 4),
			DefaultMaxPages:  envInt("DEFAULT_MAX_PAGES", 1),
			MaxAllowedPages:  envInt("MAX_ALLOWED_PAGES", 20),
		},
	)

	port := envOrDefault("PORT", "8080")
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           httpadapter.NewHandler(svc).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("http server listening", "port", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http shutdown error", "error", err)
	}
	svc.Wait()
	logger.Info("shutdown complete")
}

func buildFetcher(logger *slog.Logger) domain.HTMLFetcher {
	listFixture := os.Getenv("LOCAL_LIST_FIXTURE")
	itemFixture := os.Getenv("LOCAL_ITEM_FIXTURE")
	if listFixture != "" || itemFixture != "" {
		logger.Info("using local HTML fixture fetcher", "list", listFixture, "item", itemFixture)
		return fetcher.NewLocalFixtureFetcher(listFixture, itemFixture)
	}
	return fetcher.NewHTTPFetcher(30*time.Second, os.Getenv("SCRAPER_USER_AGENT"))
}

func buildStorage(ctx context.Context, logger *slog.Logger) (domain.ImageStorage, error) {
	bucket := os.Getenv("S3_BUCKET")
	if bucket == "" {
		logger.Warn("S3_BUCKET not set; using passthrough image storage (original URLs will be stored)")
		return storage.PassthroughStorage{}, nil
	}
	return storage.NewS3ImageStorage(ctx, storage.S3Config{
		Bucket:          bucket,
		Region:          envOrDefault("AWS_REGION", "us-east-1"),
		Endpoint:        os.Getenv("S3_ENDPOINT"),
		AccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		PublicBaseURL:   os.Getenv("S3_PUBLIC_BASE_URL"),
		PathStyle:       os.Getenv("S3_PATH_STYLE") == "true",
		HTTPTimeout:     30 * time.Second,
	})
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
