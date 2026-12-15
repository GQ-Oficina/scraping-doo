package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

// ServiceConfig tunes concurrency and pagination limits for ScrapeService.
type ServiceConfig struct {
	ItemConcurrency  int
	ImageConcurrency int
	DefaultMaxPages  int
	MaxAllowedPages  int
}

// ScrapeService orchestrates asynchronous listing scraping, S3 image uploads, and DB persistence.
type ScrapeService struct {
	fetcher domain.HTMLFetcher
	parser  domain.SiteParser
	storage domain.ImageStorage
	repo    domain.ProductRepository
	jobs    domain.JobStore
	logger  *slog.Logger
	cfg     ServiceConfig

	baseCtx context.Context
	wg      sync.WaitGroup
}

// NewScrapeService constructs a ScrapeService with safe concurrency defaults.
func NewScrapeService(
	baseCtx context.Context,
	fetcher domain.HTMLFetcher,
	parser domain.SiteParser,
	storage domain.ImageStorage,
	repo domain.ProductRepository,
	jobs domain.JobStore,
	logger *slog.Logger,
	cfg ServiceConfig,
) *ScrapeService {
	if cfg.ItemConcurrency <= 0 {
		cfg.ItemConcurrency = 4
	}
	if cfg.ImageConcurrency <= 0 {
		cfg.ImageConcurrency = 4
	}
	if cfg.MaxAllowedPages <= 0 {
		cfg.MaxAllowedPages = 200
	}
	if logger == nil {
		logger = slog.Default()
	}
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	return &ScrapeService{
		fetcher: fetcher,
		parser:  parser,
		storage: storage,
		repo:    repo,
		jobs:    jobs,
		logger:  logger,
		cfg:     cfg,
		baseCtx: baseCtx,
	}
}

// StartScrape validates the request, registers an async job, and starts background processing.
func (s *ScrapeService) StartScrape(req domain.ScrapeRequest) (domain.ScrapeJob, error) {
	if err := s.validateRequest(&req); err != nil {
		return domain.ScrapeJob{}, err
	}

	jobID, err := newJobID()
	if err != nil {
		return domain.ScrapeJob{}, fmt.Errorf("generate job id: %w", err)
	}

	now := time.Now().UTC()
	job := domain.ScrapeJob{
		ID:        jobID,
		Status:    domain.JobStatusPending,
		SourceURL: req.URL,
		AccountID: req.AccountID,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.jobs.Create(job); err != nil {
		return domain.ScrapeJob{}, fmt.Errorf("create job: %w", err)
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.executeJob(s.baseCtx, jobID, req)
	}()

	return job, nil
}

// GetJob returns the current status of a scrape job.
func (s *ScrapeService) GetJob(id string) (domain.ScrapeJob, error) {
	if strings.TrimSpace(id) == "" {
		return domain.ScrapeJob{}, fmt.Errorf("%w: job id is required", domain.ErrInvalidInput)
	}
	return s.jobs.Get(id)
}

// Wait blocks until all in-flight background scrape jobs finish.
func (s *ScrapeService) Wait() {
	s.wg.Wait()
}

func (s *ScrapeService) validateRequest(req *domain.ScrapeRequest) error {
	req.URL = strings.TrimSpace(req.URL)
	req.AccountID = strings.TrimSpace(req.AccountID)

	parsed, err := url.Parse(req.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: valid http/https url is required", domain.ErrInvalidInput)
	}
	if req.AccountID == "" {
		return fmt.Errorf("%w: accountId is required", domain.ErrInvalidInput)
	}
	if req.ScrapeAll || req.MaxPages <= 0 {
		if !req.ScrapeAll && s.cfg.DefaultMaxPages > 0 {
			req.MaxPages = s.cfg.DefaultMaxPages
		} else {
			req.MaxPages = s.cfg.MaxAllowedPages
		}
	}
	if req.MaxPages > s.cfg.MaxAllowedPages {
		req.MaxPages = s.cfg.MaxAllowedPages
	}
	return nil
}

type listingPageURLBuilder interface {
	PageURL(rawURL string, pageNum int) string
}

func (s *ScrapeService) executeJob(ctx context.Context, jobID string, req domain.ScrapeRequest) {
	_ = s.jobs.Update(jobID, func(j *domain.ScrapeJob) {
		j.Status = domain.JobStatusRunning
		j.UpdatedAt = time.Now().UTC()
	})

	startURL := req.URL
	if normalizer, ok := s.parser.(interface{ NormalizeListingURL(string) string }); ok {
		startURL = normalizer.NormalizeListingURL(startURL)
	}

	visitedPages := make(map[string]struct{})
	seenDetails := make(map[string]struct{})
	currentURL := startURL
	totalResults := 0
	estimatedPages := 0
	consecutiveFailures := 0
	consecutiveEmpty := 0

	for pageIndex := 1; pageIndex <= req.MaxPages && currentURL != "" && ctx.Err() == nil; pageIndex++ {
		if _, visited := visitedPages[currentURL]; visited {
			break
		}
		visitedPages[currentURL] = struct{}{}

		page, err := s.fetchAndParsePageWithRetry(ctx, currentURL, 2)
		if err != nil {
			if pageIndex == 1 {
				s.failJob(jobID, fmt.Sprintf("collect listings: %v", err))
				return
			}
			consecutiveFailures++
			s.logger.Warn("failed listing page after retry",
				"url", currentURL, "page", pageIndex, "error", err)
			_ = s.jobs.Update(jobID, func(j *domain.ScrapeJob) {
				j.PagesProcessed++
				j.UpdatedAt = time.Now().UTC()
				if len(j.PageErrors) < 50 {
					j.PageErrors = append(j.PageErrors, fmt.Sprintf("page %d (%s): %v", pageIndex, currentURL, err))
				}
			})
			if consecutiveFailures >= 3 {
				break
			}
			currentURL = s.fallbackNextPageURL(startURL, pageIndex+1, estimatedPages, totalResults, jobID)
			continue
		}
		consecutiveFailures = 0

		if totalResults == 0 && page.TotalResults > 0 {
			totalResults = page.TotalResults
		}
		if estimatedPages == 0 {
			estimatedPages = estimateTotalPages(page.TotalPages, totalResults, len(page.Items))
		}

		newItems := make([]domain.ListingItem, 0, len(page.Items))
		for _, item := range page.Items {
			if _, exists := seenDetails[item.DetailURL]; exists {
				s.logger.Info("duplicate listing skipped (same scrape run)", "detail_url", item.DetailURL, "page_url", currentURL)
				continue
			}
			seenDetails[item.DetailURL] = struct{}{}
			newItems = append(newItems, item)
		}

		if len(newItems) == 0 {
			consecutiveEmpty++
		} else {
			consecutiveEmpty = 0
		}

		_ = s.jobs.Update(jobID, func(j *domain.ScrapeJob) {
			if j.TotalResults == 0 && totalResults > 0 {
				j.TotalResults = totalResults
			}
			if j.EstimatedPages == 0 && estimatedPages > 0 {
				j.EstimatedPages = estimatedPages
			}
			j.TotalFound += len(newItems)
			j.PagesProcessed++
			j.UpdatedAt = time.Now().UTC()
		})

		s.processItemsConcurrently(ctx, jobID, req, newItems)

		if totalResults > 0 && s.jobProcessedCount(jobID) >= totalResults {
			break
		}
		if consecutiveEmpty >= 2 {
			break
		}
		currentURL = page.NextPageURL
	}

	_ = s.jobs.Update(jobID, func(j *domain.ScrapeJob) {
		now := time.Now().UTC()
		j.UpdatedAt = now
		j.CompletedAt = &now
		if j.TotalFound > 0 && j.Succeeded == 0 && j.Failed > 0 {
			j.Status = domain.JobStatusFailed
			j.ErrorMessage = "all property items failed to process"
			return
		}
		j.Status = domain.JobStatusCompleted
	})
}

func (s *ScrapeService) fetchAndParsePageWithRetry(ctx context.Context, pageURL string, maxAttempts int) (domain.ListingPage, error) {
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		body, err := s.fetcher.Fetch(ctx, pageURL)
		if err != nil {
			lastErr = err
		} else {
			page, parseErr := s.parser.ParseListing(body, pageURL)
			body.Close()
			if parseErr == nil {
				return page, nil
			}
			lastErr = parseErr
		}
		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				return domain.ListingPage{}, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	return domain.ListingPage{}, lastErr
}

func (s *ScrapeService) fallbackNextPageURL(
	startURL string,
	nextPageNum int,
	estimatedPages int,
	totalResults int,
	jobID string,
) string {
	builder, ok := s.parser.(listingPageURLBuilder)
	if !ok {
		return ""
	}
	hasMoreByPages := estimatedPages > 0 && nextPageNum <= estimatedPages
	hasMoreByResults := totalResults > 0 && s.jobProcessedCount(jobID) < totalResults
	if !hasMoreByPages && !hasMoreByResults {
		return ""
	}
	return builder.PageURL(startURL, nextPageNum)
}

func (s *ScrapeService) jobProcessedCount(jobID string) int {
	job, err := s.jobs.Get(jobID)
	if err != nil {
		return 0
	}
	return job.Processed
}

func estimateTotalPages(parsedTotalPages, totalResults, pageSize int) int {
	estimated := parsedTotalPages
	if totalResults > 0 && pageSize > 0 {
		byResults := (totalResults + pageSize - 1) / pageSize
		if byResults > estimated {
			estimated = byResults
		}
	}
	return estimated
}

func (s *ScrapeService) processItemsConcurrently(
	ctx context.Context,
	jobID string,
	req domain.ScrapeRequest,
	items []domain.ListingItem,
) {
	if len(items) == 0 {
		return
	}

	jobsCh := make(chan domain.ListingItem)
	var workers sync.WaitGroup
	workerCount := s.cfg.ItemConcurrency
	if len(items) < workerCount {
		workerCount = len(items)
	}

	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for item := range jobsCh {
				uploadedCount, err := s.processSingleItem(ctx, req, item)
				_ = s.jobs.Update(jobID, func(j *domain.ScrapeJob) {
					j.Processed++
					j.UpdatedAt = time.Now().UTC()
					if err != nil {
						j.Failed++
						if len(j.ItemErrors) < 50 {
							j.ItemErrors = append(j.ItemErrors, fmt.Sprintf("%s: %v", item.DetailURL, err))
						}
						return
					}
					j.Succeeded++
					j.ImagesSaved += uploadedCount
				})
			}
		}()
	}

	for _, item := range items {
		select {
		case <-ctx.Done():
			close(jobsCh)
			workers.Wait()
			return
		case jobsCh <- item:
		}
	}
	close(jobsCh)
	workers.Wait()
}

func (s *ScrapeService) processSingleItem(
	ctx context.Context,
	req domain.ScrapeRequest,
	item domain.ListingItem,
) (int, error) {
	body, err := s.fetcher.Fetch(ctx, item.DetailURL)
	if err != nil {
		return 0, fmt.Errorf("fetch detail: %w", err)
	}
	prop, parseErr := s.parser.ParseProperty(body, item.DetailURL)
	body.Close()
	if parseErr != nil {
		return 0, fmt.Errorf("parse detail: %w", parseErr)
	}

	if prop.ExternalID == "" {
		prop.ExternalID = item.ExternalID
	}
	if prop.ExternalSource == "" {
		prop.ExternalSource = s.parser.SourceName()
	}

	keyPrefix := path.Join("products", sanitizeKeySegment(req.AccountID), sanitizeKeySegment(prop.ExternalSource), sanitizeKeySegment(prop.ExternalID))
	uploadedURLs := s.uploadImagesConcurrently(ctx, prop.ImageURLs, keyPrefix)
	if len(prop.ImageURLs) > 0 && len(uploadedURLs) == 0 {
		return 0, fmt.Errorf("all %d image uploads failed", len(prop.ImageURLs))
	}

	record := buildProductRecord(req, prop, uploadedURLs, time.Now().UTC())
	if err := s.repo.UpsertProduct(ctx, record); err != nil {
		return 0, fmt.Errorf("upsert product: %w", err)
	}
	return len(uploadedURLs), nil
}

func (s *ScrapeService) uploadImagesConcurrently(ctx context.Context, imageURLs []string, keyPrefix string) []string {
	if len(imageURLs) == 0 {
		return []string{}
	}

	results := make([]string, len(imageURLs))
	type task struct {
		idx int
		url string
	}

	tasks := make(chan task)
	var wg sync.WaitGroup
	workerCount := s.cfg.ImageConcurrency
	if len(imageURLs) < workerCount {
		workerCount = len(imageURLs)
	}

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range tasks {
				uploadedURL, err := s.storage.UploadFromURL(ctx, t.url, keyPrefix)
				if err != nil {
					s.logger.Warn("image upload failed, skipping image",
						"source_url", t.url, "error", err)
					continue
				}
				results[t.idx] = uploadedURL
			}
		}()
	}

	for i, imgURL := range imageURLs {
		select {
		case <-ctx.Done():
			close(tasks)
			wg.Wait()
			return compactNonEmpty(results)
		case tasks <- task{idx: i, url: imgURL}:
		}
	}
	close(tasks)
	wg.Wait()

	return compactNonEmpty(results)
}

func (s *ScrapeService) failJob(jobID, msg string) {
	_ = s.jobs.Update(jobID, func(j *domain.ScrapeJob) {
		now := time.Now().UTC()
		j.Status = domain.JobStatusFailed
		j.ErrorMessage = msg
		j.UpdatedAt = now
		j.CompletedAt = &now
	})
}

// FormatPriceCents formats integer cents as a fixed 2-decimal string (e.g. "50000000.00").
func FormatPriceCents(cents int64) string {
	if cents < 0 {
		cents = 0
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func buildProductRecord(
	req domain.ScrapeRequest,
	prop domain.Property,
	images []string,
	syncedAt time.Time,
) domain.ProductRecord {
	currency := prop.Currency
	if currency == "" {
		currency = "USD"
	}
	askingPrice := FormatPriceCents(prop.PriceCents)
	metadata, detail, visible := buildManagedProperty(req, prop, images, askingPrice)

	stock := 0
	if visible {
		stock = 1
	}

	return domain.ProductRecord{
		AccountID:      req.AccountID,
		CategoryID:     req.CategoryID,
		AssignedToID:   req.AssignedToID,
		Name:           prop.Name,
		Description:    prop.Description,
		Price:          askingPrice,
		SKU:            prop.ExternalID,
		Stock:          stock,
		Currency:       currency,
		Metadata:       metadata,
		Images:         images,
		IsActive:       visible,
		IsDelete:       false,
		ExternalID:     prop.ExternalID,
		ExternalSource: prop.ExternalSource,
		LastSyncedAt:   syncedAt,
		PropertyDetail: detail,
	}
}

func compactNonEmpty(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func sanitizeKeySegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, s)
}

func newJobID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	), nil
}
