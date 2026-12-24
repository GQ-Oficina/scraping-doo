package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/repository"
	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

type stubStructuredSource struct {
	name        string
	matchPrefix string
	props       []domain.Property
	fetchErr    error
	validateErr error
	gotReq      domain.ScrapeRequest
}

func (s *stubStructuredSource) Name() string { return s.name }

func (s *stubStructuredSource) MatchesURL(rawURL string) bool {
	return s.matchPrefix != "" && strings.HasPrefix(rawURL, s.matchPrefix)
}

func (s *stubStructuredSource) Validate(_ domain.ScrapeRequest) error {
	return s.validateErr
}

func (s *stubStructuredSource) FetchProperties(_ context.Context, req domain.ScrapeRequest) ([]domain.Property, error) {
	s.gotReq = req
	if s.fetchErr != nil {
		return nil, s.fetchErr
	}
	return s.props, nil
}

func TestScrapeService_RegisterStructuredSourceValidation(t *testing.T) {
	cases := []struct {
		name   string
		source domain.StructuredSource
	}{
		{name: "nil source", source: nil},
		{name: "empty name", source: &stubStructuredSource{name: "   "}},
		{name: "conflicts with HTML source", source: &stubStructuredSource{name: "MyRealtyRealEstate.com"}},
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
			err := svc.RegisterStructuredSource(tc.source)
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestScrapeService_ProvidersAndRouting(t *testing.T) {
	repo := &mockRepo{}
	svc := application.NewScrapeService(
		context.Background(),
		&stubFetcher{},
		&stubParser{},
		&stubStorage{},
		repo,
		repository.NewMemoryJobStore(),
		nil,
		application.ServiceConfig{ItemConcurrency: 2, ImageConcurrency: 2},
	)

	yad2 := &stubStructuredSource{
		name:        "yad2",
		matchPrefix: "https://www.yad2.co.il/",
		props: []domain.Property{
			{
				ExternalID:    "yad2-123",
				SourceURL:     "https://www.yad2.co.il/item/123",
				Name:          "דירה 4 חדרים בשדרות",
				Description:   "דירה מרווחת עם ממ״ד, מעלית, מרפסת ומחסן",
				PriceCents:    165000000,
				Currency:      "ILS",
				PropertyType:  "דירה",
				ListingStatus: "מוכר",
				City:          "שדרות",
				Attributes: map[string]string{
					"Built Area Sqm": "95",
					"Total Rooms":    "4",
				},
				GeneralFeatures: map[string]string{
					"Balcony Area Sqm": "12",
				},
				ImageURLs: []string{"https://img.yad2.co.il/1.jpg"},
			},
		},
	}
	if err := svc.RegisterStructuredSource(yad2); err != nil {
		t.Fatalf("RegisterStructuredSource: %v", err)
	}

	providers := svc.Providers()
	if len(providers) != 2 {
		t.Fatalf("expected 2 providers, got %+v", providers)
	}
	if providers[0].Name != "myrealtyrealestate.com" || providers[0].Kind != "html" {
		t.Errorf("unexpected first provider: %+v", providers[0])
	}
	if providers[1].Name != "yad2" || providers[1].Kind != "structured" {
		t.Errorf("unexpected second provider: %+v", providers[1])
	}

	t.Run("routes by explicit provider with filters and no URL", func(t *testing.T) {
		job, err := svc.StartScrape(domain.ScrapeRequest{
			Provider:  "yad2",
			AccountID: "acc-il",
			Filters:   map[string]any{"city": "Sderot", "deal": "מוכר"},
		})
		if err != nil {
			t.Fatalf("StartScrape: %v", err)
		}
		if job.Provider != "yad2" {
			t.Errorf("job.Provider = %q, want yad2", job.Provider)
		}
		svc.Wait()

		final, err := svc.GetJob(job.ID)
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		if final.Status != domain.JobStatusCompleted || final.Succeeded != 1 || final.ImagesSaved != 1 {
			t.Fatalf("unexpected final job: %+v", final)
		}
		if yad2.gotReq.Filters["city"] != "Sderot" {
			t.Errorf("expected filters to pass through, got %+v", yad2.gotReq.Filters)
		}
		if len(repo.records) != 1 {
			t.Fatalf("expected 1 persisted record, got %d", len(repo.records))
		}
		rec := repo.records[0]
		if rec.ExternalSource != "yad2" || rec.Currency != "ILS" {
			t.Errorf("unexpected source/currency: %s/%s", rec.ExternalSource, rec.Currency)
		}
		if rec.Metadata["countryCode"] != nil {
			t.Errorf("unexpected top-level countryCode")
		}
		if loc, ok := rec.Metadata["location"].(map[string]any); !ok || loc["countryCode"] != "IL" {
			t.Errorf("expected location.countryCode = IL, got %+v", rec.Metadata["location"])
		}
		if rec.Metadata["listingType"] != "SALE" || rec.Metadata["group"] != "APARTMENT" || rec.Metadata["type"] != "APARTMENT_STANDARD" {
			t.Errorf("unexpected metadata classification: %+v", rec.Metadata)
		}
		if rec.Metadata["squareMeters"] != float64(95) {
			t.Errorf("squareMeters = %v, want 95", rec.Metadata["squareMeters"])
		}
		if rec.Metadata["balconyAreaSqm"] != float64(12) {
			t.Errorf("balconyAreaSqm = %v, want 12", rec.Metadata["balconyAreaSqm"])
		}
		draft := rec.PropertyDetail.Data.Draft
		if draft.Extras["terraceBalcony"] != true || draft.Extras["elevator"] != true || draft.Extras["propertyStorage"] != true {
			t.Errorf("expected Hebrew extras detected, got %+v", draft.Extras)
		}
	})

	t.Run("routes by URL match when provider is omitted", func(t *testing.T) {
		job, err := svc.StartScrape(domain.ScrapeRequest{
			URL:       "https://www.yad2.co.il/realestate/forsale",
			AccountID: "acc-il",
		})
		if err != nil {
			t.Fatalf("StartScrape: %v", err)
		}
		svc.Wait()

		final, err := svc.GetJob(job.ID)
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		if final.Provider != "yad2" || final.Status != domain.JobStatusCompleted {
			t.Fatalf("unexpected final job: %+v", final)
		}
	})

	t.Run("rejects unknown provider", func(t *testing.T) {
		_, err := svc.StartScrape(domain.ScrapeRequest{
			Provider:  "unknown-portal",
			AccountID: "acc-il",
		})
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})
}

func TestScrapeService_StructuredSourceValidationAndErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "budget exceeded", err: domain.ErrBudgetExceeded, wantErr: domain.ErrBudgetExceeded},
		{name: "cooldown active", err: domain.ErrCooldownActive, wantErr: domain.ErrCooldownActive},
		{name: "provider unavailable", err: domain.ErrProviderUnavailable, wantErr: domain.ErrProviderUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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
			_ = svc.RegisterStructuredSource(&stubStructuredSource{
				name:        "madlan",
				validateErr: tc.err,
			})

			_, err := svc.StartScrape(domain.ScrapeRequest{
				Provider:  "madlan",
				AccountID: "acc-1",
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}

	t.Run("marks job failed when FetchProperties errors", func(t *testing.T) {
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
		_ = svc.RegisterStructuredSource(&stubStructuredSource{
			name:     "homeless",
			fetchErr: errors.New("upstream timeout"),
		})

		job, err := svc.StartScrape(domain.ScrapeRequest{Provider: "homeless", AccountID: "acc-1"})
		if err != nil {
			t.Fatalf("StartScrape: %v", err)
		}
		svc.Wait()

		final, _ := svc.GetJob(job.ID)
		if final.Status != domain.JobStatusFailed || !strings.Contains(final.ErrorMessage, "upstream timeout") {
			t.Fatalf("unexpected failed job: %+v", final)
		}
	})

	t.Run("skips property missing externalId and saves valid sibling", func(t *testing.T) {
		repo := &mockRepo{}
		svc := application.NewScrapeService(
			context.Background(),
			&stubFetcher{},
			&stubParser{},
			&stubStorage{},
			repo,
			repository.NewMemoryJobStore(),
			nil,
			application.ServiceConfig{ItemConcurrency: 1},
		)
		_ = svc.RegisterStructuredSource(&stubStructuredSource{
			name: "yad2",
			props: []domain.Property{
				{Name: "Missing ID", Currency: "ILS", PropertyType: "דירה", ListingStatus: "משכיר"},
				{ExternalID: "ok-1", Name: "Valid", Currency: "ILS", PropertyType: "דירה", ListingStatus: "משכיר"},
			},
		})

		job, err := svc.StartScrape(domain.ScrapeRequest{Provider: "yad2", AccountID: "acc-1"})
		if err != nil {
			t.Fatalf("StartScrape: %v", err)
		}
		svc.Wait()

		final, _ := svc.GetJob(job.ID)
		if final.Status != domain.JobStatusCompleted || final.Succeeded != 1 || final.Failed != 1 {
			t.Fatalf("unexpected final job: %+v", final)
		}
		if len(repo.records) != 1 || repo.records[0].Metadata["listingType"] != "RENT" {
			t.Fatalf("unexpected persisted record: %+v", repo.records)
		}
	})
}
