package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/apify"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/broker"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/fetcher"
	httpadapter "github.com/gqsoftware/scrappy-doo/internal/adapters/http"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/parser"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/repository"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/storage"
	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

func main() {
	bootstrapLogger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := loadDotEnv(".env"); err != nil {
		bootstrapLogger.Warn("failed to load .env file", "error", err)
	}

	logWriter, logFile, err := buildLogWriter()
	if err != nil {
		bootstrapLogger.Warn("log file disabled, falling back to stdout", "error", err)
		logWriter = os.Stdout
	}
	if logFile != nil {
		defer logFile.Close()
	}

	logger := slog.New(slog.NewJSONHandler(logWriter, nil))
	if logFile != nil {
		logger.Info("log file enabled", "path", logFile.Name())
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

	htmlFetcher, err := buildFetcher(logger)
	if err != nil {
		logger.Error("failed to initialize html fetcher", "error", err)
		os.Exit(1)
	}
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
			DefaultMaxPages:  envInt("DEFAULT_MAX_PAGES", 0),
			MaxAllowedPages:  envInt("MAX_ALLOWED_PAGES", 200),
		},
	)
	registerApifyProviders(svc, logger)

	brokerClient := broker.NewClient(broker.Config{
		Origin:    os.Getenv("BROKER_ORIGIN"),
		BridgeKey: os.Getenv("AIVY_BRIDGE_KEY"),
	})
	if brokerClient.Configured() {
		logger.Info("Broker_BE bridge enabled", "origin", strings.TrimRight(os.Getenv("BROKER_ORIGIN"), "/"))
	} else {
		logger.Info("BROKER_ORIGIN or AIVY_BRIDGE_KEY not configured; /api/v1/broker/* disabled")
	}

	mux := http.NewServeMux()
	mux.Handle("/", httpadapter.NewHandler(svc).Routes())
	broker.NewHandler(brokerClient).Register(mux)

	port := envOrDefault("PORT", "5001")
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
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
	if closer, ok := htmlFetcher.(io.Closer); ok {
		if err := closer.Close(); err != nil {
			logger.Error("failed to close html fetcher", "error", err)
		}
	}
	logger.Info("shutdown complete")
}

func buildFetcher(logger *slog.Logger) (domain.HTMLFetcher, error) {
	listFixture := os.Getenv("LOCAL_LIST_FIXTURE")
	itemFixture := os.Getenv("LOCAL_ITEM_FIXTURE")
	if listFixture != "" || itemFixture != "" {
		logger.Info("using local HTML fixture fetcher", "list", listFixture, "item", itemFixture)
		return fetcher.NewLocalFixtureFetcher(listFixture, itemFixture), nil
	}

	mode := strings.ToLower(strings.TrimSpace(envOrDefault("FETCHER", "http")))
	switch mode {
	case "rod":
		cfg := fetcher.RodFetcherConfig{
			BrowserBin: strings.TrimSpace(os.Getenv("ROD_BROWSER_BIN")),
			Headless:   boolPtr(envBool("ROD_HEADLESS", true)),
			Timeout:    time.Duration(envInt("ROD_TIMEOUT_SECONDS", 45)) * time.Second,
			UserAgent:  os.Getenv("SCRAPER_USER_AGENT"),
			Logger:     logger,
		}
		logger.Info("using rod browser fetcher", "browser_bin", cfg.BrowserBin, "headless", *cfg.Headless, "timeout", cfg.Timeout.String())
		return fetcher.NewRodFetcher(cfg)
	case "flaresolverr", "flare":
		cfg := fetcher.FlareSolverrFetcherConfig{
			BaseURL:           envOrDefault("FLARESOLVERR_URL", "http://localhost:8191"),
			Timeout:           time.Duration(envInt("FLARESOLVERR_TIMEOUT_SECONDS", 90)) * time.Second,
			Session:           envOrDefault("FLARESOLVERR_SESSION", "scrappy"),
			HTTPClientTimeout: 30 * time.Second,
			Logger:            logger,
		}
		logger.Info("using flaresolverr fetcher", "base_url", cfg.BaseURL, "timeout", cfg.Timeout.String(), "session_configured", cfg.Session != "")
		return fetcher.NewFlareSolverrFetcher(cfg)
	case "http", "":
		return fetcher.NewHTTPFetcher(30*time.Second, os.Getenv("SCRAPER_USER_AGENT")), nil
	default:
		logger.Warn("unknown FETCHER value, falling back to http", "value", mode)
		return fetcher.NewHTTPFetcher(30*time.Second, os.Getenv("SCRAPER_USER_AGENT")), nil
	}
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

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}

func boolPtr(v bool) *bool {
	return &v
}

func buildLogWriter() (io.Writer, *os.File, error) {
	path := strings.TrimSpace(os.Getenv("LOG_FILE"))
	if path == "" {
		if err := os.MkdirAll("log", 0o755); err != nil {
			return nil, nil, err
		}
		path = filepath.Join("log", "scrappy-"+time.Now().Format("20060102-150405")+".log")
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, nil, err
		}
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, err
	}
	return io.MultiWriter(os.Stdout, f), f, nil
}

func registerApifyProviders(svc *application.ScrapeService, logger *slog.Logger) {
	token := strings.TrimSpace(os.Getenv("APIFY_TOKEN"))
	if token == "" {
		logger.Info("APIFY_TOKEN not set; Apify structured providers disabled")
		return
	}

	client, err := apify.NewClient(apify.ClientConfig{
		Token:   token,
		BaseURL: os.Getenv("APIFY_BASE_URL"),
		Timeout: time.Duration(envInt("APIFY_TIMEOUT_SECONDS", 120)) * time.Second,
	})
	if err != nil {
		logger.Error("failed to initialize Apify client", "error", err)
		return
	}

	guard := apify.NewRunGuard(apify.GuardConfig{
		MonthlyBudgetCents: envInt("APIFY_MONTHLY_BUDGET_CENTS", 2500),
		MaxRunCents:        envInt("APIFY_MAX_RUN_CENTS", 36),
		Cooldown:           time.Duration(envInt("APIFY_COOLDOWN_MINUTES", 30)) * time.Minute,
	})
	maxItems := envInt("APIFY_MAX_ITEMS", 10)
	includePhones := envBool("APIFY_INCLUDE_PHONES", false)

	actors := []struct {
		provider string
		envKey   string
	}{
		{provider: apify.ProviderYad2, envKey: "APIFY_ACTOR_YAD2"},
		{provider: apify.ProviderMadlan, envKey: "APIFY_ACTOR_MADLAN"},
		{provider: apify.ProviderHomeless, envKey: "APIFY_ACTOR_HOMELESS"},
	}

	for _, entry := range actors {
		actorID := strings.TrimSpace(os.Getenv(entry.envKey))
		if actorID == "" {
			continue
		}
		src, err := apify.NewSource(apify.SourceConfig{
			Provider:      entry.provider,
			ActorID:       actorID,
			MaxItems:      maxItems,
			IncludePhones: includePhones,
			Runner:        client,
			Guard:         guard,
		})
		if err != nil {
			logger.Error("failed to initialize Apify provider", "provider", entry.provider, "error", err)
			continue
		}
		if err := svc.RegisterStructuredSource(src); err != nil {
			logger.Error("failed to register Apify provider", "provider", entry.provider, "error", err)
			continue
		}
		logger.Info("registered Apify structured provider", "provider", entry.provider, "actor_id", actorID, "max_items", maxItems)
	}
}
