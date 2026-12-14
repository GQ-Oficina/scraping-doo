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
