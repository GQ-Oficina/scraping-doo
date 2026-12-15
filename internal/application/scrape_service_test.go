package application_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/repository"
	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

type stubFetcher struct {
	pages map[string]string
	err   error
}

func (f *stubFetcher) Fetch(_ context.Context, targetURL string) (io.ReadCloser, error) {
	if f.err != nil {
		return nil, f.err
	}
	body, ok := f.pages[targetURL]
	if !ok {
		return nil, errors.New("not found")
	}
	return io.NopCloser(strings.NewReader(body)), nil
}

type stubParser struct {
	listing domain.ListingPage
	props   map[string]domain.Property
}

func (p *stubParser) SourceName() string { return "myrealtyrealestate.com" }

func (p *stubParser) ParseListing(_ io.Reader, _ string) (domain.ListingPage, error) {
	return p.listing, nil
}

func (p *stubParser) ParseProperty(_ io.Reader, sourceURL string) (domain.Property, error) {
	prop, ok := p.props[sourceURL]
	if !ok {
		return domain.Property{}, errors.New("missing prop")
	}
	return prop, nil
}

type stubStorage struct {
	failURL string
}

func (s *stubStorage) UploadFromURL(_ context.Context, sourceURL string, keyPrefix string) (string, error) {
	if sourceURL == s.failURL {
		return "", errors.New("upload error")
	}
	return "https://my-bucket.s3.us-east-1.amazonaws.com/" + keyPrefix + "/img.webp", nil
}

type mockRepo struct {
	mu      sync.Mutex
	records []domain.ProductRecord
	err     error
}

func (r *mockRepo) UpsertProduct(_ context.Context, record domain.ProductRecord) error {
	if r.err != nil {
		return r.err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, record)
	return nil
}

func TestScrapeService_StartScrapeValidation(t *testing.T) {
	cases := []struct {
		name string
		req  domain.ScrapeRequest
	}{
		{name: "missing url", req: domain.ScrapeRequest{AccountID: "acc-1"}},
		{name: "non-http url", req: domain.ScrapeRequest{URL: "ftp://example.com", AccountID: "acc-1"}},
		{name: "missing accountId", req: domain.ScrapeRequest{URL: "https://example.com/list"}},
	}

	svc := application.NewScrapeService(
		context.Background(),
		&stubFetcher{},
		&stubParser{},
		&stubStorage{},
		&mockRepo{},
		repository.NewMemoryJobStore(),
		nil,
		application.ServiceConfig{},
	)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.StartScrape(tc.req)
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestScrapeService_ProcessesListingAndFormatsProduct(t *testing.T) {
	listURL := "https://www.myrealtyrealestate.com/index.php?display=Miami"
	detailURL := "https://www.myrealtyrealestate.com/property/43-A12044843-1224-s-venetian-way"

	repo := &mockRepo{}
	jobs := repository.NewMemoryJobStore()
	svc := application.NewScrapeService(
		context.Background(),
		&stubFetcher{pages: map[string]string{
			listURL:   "<html>list</html>",
			detailURL: "<html>detail</html>",
		}},
		&stubParser{
			listing: domain.ListingPage{
				TotalResults: 1,
				Items:        []domain.ListingItem{{ExternalID: "A12044843", DetailURL: detailURL}},
			},
			props: map[string]domain.Property{
				detailURL: {
					ExternalID:     "A12044843",
					ExternalSource: "myrealtyrealestate.com",
					SourceURL:      detailURL,
					Name:           "1224 S Venetian Way, Miami, FL, 33139",
					Description:    "Waterfront home",
					PriceCents:     5000000000,
					Currency:       "USD",
					ListingStatus:  "Active",
					ImageURLs:      []string{"https://cdn.example.com/1.jpg", "https://cdn.example.com/fail.jpg"},
				},
			},
		},
		&stubStorage{failURL: "https://cdn.example.com/fail.jpg"},
		repo,
		jobs,
		nil,
		application.ServiceConfig{ItemConcurrency: 2, ImageConcurrency: 2},
	)

	job, err := svc.StartScrape(domain.ScrapeRequest{
		URL:       listURL,
		AccountID: "acc-123",
	})
	if err != nil {
		t.Fatalf("StartScrape failed: %v", err)
	}

	svc.Wait()

	finalJob, err := svc.GetJob(job.ID)
	if err != nil {
		t.Fatalf("GetJob failed: %v", err)
	}
	if finalJob.Status != domain.JobStatusCompleted {
		t.Fatalf("expected completed status, got %s (%s)", finalJob.Status, finalJob.ErrorMessage)
	}
	if finalJob.Succeeded != 1 || finalJob.ImagesSaved != 1 {
		t.Fatalf("unexpected job counters: %+v", finalJob)
	}
	if len(repo.records) != 1 {
		t.Fatalf("expected 1 persisted product, got %d", len(repo.records))
	}

	rec := repo.records[0]
	if rec.Price != "50000000.00" {
		t.Errorf("Price = %q, want 50000000.00", rec.Price)
	}
	if rec.AccountID != "acc-123" || rec.ExternalID != "A12044843" {
		t.Errorf("unexpected identity fields: %+v", rec)
	}
	if len(rec.Images) != 1 || !strings.Contains(rec.Images[0], "s3.us-east-1.amazonaws.com") {
		t.Errorf("unexpected S3 images slice: %v", rec.Images)
	}
}

func TestFormatPriceCents(t *testing.T) {
	cases := []struct {
		cents int64
		want  string
	}{
		{cents: 0, want: "0.00"},
		{cents: 5000000000, want: "50000000.00"},
		{cents: 125050, want: "1250.50"},
	}

	for _, tc := range cases {
		if got := application.FormatPriceCents(tc.cents); got != tc.want {
			t.Errorf("FormatPriceCents(%d) = %q, want %q", tc.cents, got, tc.want)
		}
	}
}

func TestScrapeService_FailsItemWhenAllImagesFailUpload(t *testing.T) {
	listURL := "https://www.myrealtyrealestate.com/index.php?rtype=list&display=Miami"
	detailURL := "https://www.myrealtyrealestate.com/property/43-A12044843-1224-s-venetian-way"

	repo := &mockRepo{}
	svc := application.NewScrapeService(
		context.Background(),
		&stubFetcher{pages: map[string]string{listURL: "list", detailURL: "detail"}},
		&stubParser{
			listing: domain.ListingPage{
				Items: []domain.ListingItem{{ExternalID: "A12044843", DetailURL: detailURL}},
			},
			props: map[string]domain.Property{
				detailURL: {
					ExternalID:     "A12044843",
					ExternalSource: "myrealtyrealestate.com",
					ImageURLs:      []string{"https://cdn.example.com/only.jpg"},
				},
			},
		},
		&stubStorage{failURL: "https://cdn.example.com/only.jpg"},
		repo,
		repository.NewMemoryJobStore(),
		nil,
		application.ServiceConfig{},
	)

	job, err := svc.StartScrape(domain.ScrapeRequest{URL: listURL, AccountID: "acc-123"})
	if err != nil {
		t.Fatalf("StartScrape failed: %v", err)
	}
	svc.Wait()

	finalJob, err := svc.GetJob(job.ID)
	if err != nil {
		t.Fatalf("GetJob failed: %v", err)
	}
	if finalJob.Status != domain.JobStatusFailed || finalJob.Failed != 1 {
		t.Fatalf("expected failed job with 1 failed item, got %+v", finalJob)
	}
	if len(repo.records) != 0 {
		t.Fatalf("expected 0 persisted records when all images fail, got %d", len(repo.records))
	}
}

type multiPageParser struct {
	listings map[string]domain.ListingPage
	props    map[string]domain.Property
}

func (p *multiPageParser) SourceName() string { return "myrealtyrealestate.com" }

func (p *multiPageParser) PageURL(rawURL string, pageNum int) string {
	if pageNum <= 1 {
		return rawURL
	}
	return rawURL + "&page=" + string(rune('0'+pageNum))
}

func (p *multiPageParser) ParseListing(r io.Reader, _ string) (domain.ListingPage, error) {
	b, _ := io.ReadAll(r)
	page, ok := p.listings[string(b)]
	if !ok {
		return domain.ListingPage{}, errors.New("unexpected page body")
	}
	return page, nil
}

func (p *multiPageParser) ParseProperty(_ io.Reader, sourceURL string) (domain.Property, error) {
	prop, ok := p.props[sourceURL]
	if !ok {
		return domain.Property{}, errors.New("detail fetch/parse error")
	}
	return prop, nil
}

func TestScrapeService_ScrapeAllContinuesPastFailedItemsAndFailedMiddlePage(t *testing.T) {
	baseURL := "https://www.myrealtyrealestate.com/index.php?rtype=list"
	page2URL := baseURL + "&page=2"
	page3URL := baseURL + "&page=3"
	d1 := "https://www.myrealtyrealestate.com/property/1"
	d2Fail := "https://www.myrealtyrealestate.com/property/2"
	d3 := "https://www.myrealtyrealestate.com/property/3"

	repo := &mockRepo{}
	svc := application.NewScrapeService(
		context.Background(),
		&stubFetcher{pages: map[string]string{
			baseURL:  "p1",
			page3URL: "p3", // page2URL intentionally missing so page 2 fails after retry
			d1:       "detail-1",
			d2Fail:   "detail-2",
			d3:       "detail-3",
		}},
		&multiPageParser{
			listings: map[string]domain.ListingPage{
				"p1": {
					TotalResults: 3,
					TotalPages:   3,
					Items: []domain.ListingItem{
						{ExternalID: "A1", DetailURL: d1},
						{ExternalID: "A2", DetailURL: d2Fail},
					},
					NextPageURL: page2URL,
				},
				"p3": {
					TotalResults: 3,
					TotalPages:   3,
					Items:        []domain.ListingItem{{ExternalID: "A3", DetailURL: d3}},
				},
			},
			props: map[string]domain.Property{
				d1: {ExternalID: "A1", ExternalSource: "myrealtyrealestate.com", Name: "Prop 1"},
				d3: {ExternalID: "A3", ExternalSource: "myrealtyrealestate.com", Name: "Prop 3"},
				// d2Fail missing in props to simulate item failure on page 1
			},
		},
		&stubStorage{},
		repo,
		repository.NewMemoryJobStore(),
		nil,
		application.ServiceConfig{ItemConcurrency: 1, DefaultMaxPages: 1, MaxAllowedPages: 10},
	)

	job, err := svc.StartScrape(domain.ScrapeRequest{
		URL:       baseURL,
		AccountID: "acc-1",
		ScrapeAll: true,
	})
	if err != nil {
		t.Fatalf("StartScrape: %v", err)
	}
	svc.Wait()

	finalJob, err := svc.GetJob(job.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if finalJob.Status != domain.JobStatusCompleted {
		t.Fatalf("Status = %s (%s), want completed", finalJob.Status, finalJob.ErrorMessage)
	}
	if finalJob.TotalResults != 3 || finalJob.EstimatedPages != 3 {
		t.Errorf("TotalResults=%d EstimatedPages=%d, want 3/3", finalJob.TotalResults, finalJob.EstimatedPages)
	}
	if finalJob.PagesProcessed != 3 {
		t.Errorf("PagesProcessed = %d, want 3", finalJob.PagesProcessed)
	}
	if len(finalJob.PageErrors) != 1 {
		t.Errorf("PageErrors = %v, want 1 error for page 2", finalJob.PageErrors)
	}
	if finalJob.Processed != 3 || finalJob.Succeeded != 2 || finalJob.Failed != 1 {
		t.Errorf("counts processed=%d succeeded=%d failed=%d, want 3/2/1", finalJob.Processed, finalJob.Succeeded, finalJob.Failed)
	}
	if len(repo.records) != 2 {
		t.Errorf("persisted records = %d, want 2", len(repo.records))
	}
}

func TestScrapeService_OmittedMaxPagesRunsAllDetectedPages(t *testing.T) {
	baseURL := "https://www.myrealtyrealestate.com/index.php?rtype=list"
	page2URL := baseURL + "&page=2"
	d1 := "https://www.myrealtyrealestate.com/property/1"
	d2 := "https://www.myrealtyrealestate.com/property/2"

	repo := &mockRepo{}
	svc := application.NewScrapeService(
		context.Background(),
		&stubFetcher{pages: map[string]string{
			baseURL:  "p1",
			page2URL: "p2",
			d1:       "detail-1",
			d2:       "detail-2",
		}},
		&multiPageParser{
			listings: map[string]domain.ListingPage{
				"p1": {
					TotalResults: 2,
					TotalPages:   2,
					Items:        []domain.ListingItem{{ExternalID: "A1", DetailURL: d1}},
					NextPageURL:  page2URL,
				},
				"p2": {
					TotalResults: 2,
					TotalPages:   2,
					Items:        []domain.ListingItem{{ExternalID: "A2", DetailURL: d2}},
				},
			},
			props: map[string]domain.Property{
				d1: {ExternalID: "A1", ExternalSource: "myrealtyrealestate.com", Name: "Prop 1"},
				d2: {ExternalID: "A2", ExternalSource: "myrealtyrealestate.com", Name: "Prop 2"},
			},
		},
		&stubStorage{},
		repo,
		repository.NewMemoryJobStore(),
		nil,
		application.ServiceConfig{ItemConcurrency: 1},
	)

	job, err := svc.StartScrape(domain.ScrapeRequest{
		URL:       baseURL,
		AccountID: "acc-1",
	})
	if err != nil {
		t.Fatalf("StartScrape: %v", err)
	}
	svc.Wait()

	finalJob, err := svc.GetJob(job.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if finalJob.Status != domain.JobStatusCompleted {
		t.Fatalf("Status = %s (%s), want completed", finalJob.Status, finalJob.ErrorMessage)
	}
	if finalJob.PagesProcessed != 2 || finalJob.Succeeded != 2 || len(repo.records) != 2 {
		t.Fatalf("expected 2 pages and 2 persisted products, got pages=%d succeeded=%d records=%d",
			finalJob.PagesProcessed, finalJob.Succeeded, len(repo.records))
	}
}
