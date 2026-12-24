package httpadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpadapter "github.com/gqsoftware/scrappy-doo/internal/adapters/http"
	"github.com/gqsoftware/scrappy-doo/internal/adapters/repository"
	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

type noopFetcher struct{}

func (noopFetcher) Fetch(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

type noopParser struct{}

func (noopParser) SourceName() string { return "myrealtyrealestate.com" }
func (noopParser) ParseListing(_ io.Reader, _ string) (domain.ListingPage, error) {
	return domain.ListingPage{}, nil
}
func (noopParser) ParseProperty(_ io.Reader, _ string) (domain.Property, error) {
	return domain.Property{}, nil
}

type noopStorage struct{}

func (noopStorage) UploadFromURL(_ context.Context, u, _ string) (string, error) { return u, nil }

type noopRepo struct{}

func (noopRepo) UpsertProduct(_ context.Context, _ domain.ProductRecord) error { return nil }

func TestHandler_StartAndGetScrape(t *testing.T) {
	svc := application.NewScrapeService(
		context.Background(),
		noopFetcher{},
		noopParser{},
		noopStorage{},
		noopRepo{},
		repository.NewMemoryJobStore(),
		nil,
		application.ServiceConfig{},
	)
	router := httpadapter.NewHandler(svc).Routes()

	t.Run("rejects invalid body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/scrapes", bytes.NewBufferString(`{"url":"bad"}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("accepts valid job and retrieves status", func(t *testing.T) {
		body := `{"url":"https://www.myrealtyrealestate.com/index.php?display=Miami","accountId":"acc-1"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/scrapes", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusAccepted {
			t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
		}

		var created domain.ScrapeJob
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if created.ID == "" {
			t.Fatal("expected non-empty job id")
		}

		svc.Wait()

		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/scrapes/"+created.ID, nil)
		getRec := httptest.NewRecorder()
		router.ServeHTTP(getRec, getReq)

		if getRec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", getRec.Code)
		}
	})

	t.Run("returns 404 for unknown job", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/scrapes/unknown-id", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

type validatedStubSource struct {
	name string
	err  error
}

func (s validatedStubSource) Name() string                      { return s.name }
func (s validatedStubSource) MatchesURL(_ string) bool          { return false }
func (s validatedStubSource) Validate(_ domain.ScrapeRequest) error { return s.err }
func (s validatedStubSource) FetchProperties(_ context.Context, _ domain.ScrapeRequest) ([]domain.Property, error) {
	return nil, nil
}

func TestHandler_ProvidersAndSentinelErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
	}{
		{name: "cooldown active maps to 409", err: domain.ErrCooldownActive, wantCode: http.StatusConflict},
		{name: "budget exceeded maps to 429", err: domain.ErrBudgetExceeded, wantCode: http.StatusTooManyRequests},
		{name: "provider unavailable maps to 503", err: domain.ErrProviderUnavailable, wantCode: http.StatusServiceUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := application.NewScrapeService(
				context.Background(),
				noopFetcher{},
				noopParser{},
				noopStorage{},
				noopRepo{},
				repository.NewMemoryJobStore(),
				nil,
				application.ServiceConfig{},
			)
			if err := svc.RegisterStructuredSource(validatedStubSource{name: "yad2", err: tc.err}); err != nil {
				t.Fatalf("RegisterStructuredSource: %v", err)
			}
			router := httpadapter.NewHandler(svc).Routes()

			listReq := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
			listRec := httptest.NewRecorder()
			router.ServeHTTP(listRec, listReq)
			if listRec.Code != http.StatusOK {
				t.Fatalf("GET /api/v1/providers = %d, want 200", listRec.Code)
			}
			var payload struct {
				Providers []domain.ProviderInfo `json:"providers"`
			}
			if err := json.Unmarshal(listRec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode providers: %v", err)
			}
			if len(payload.Providers) != 2 || payload.Providers[1].Name != "yad2" {
				t.Fatalf("unexpected providers: %+v", payload.Providers)
			}

			body := `{"provider":"yad2","accountId":"acc-1"}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/scrapes", bytes.NewBufferString(body))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("POST /api/v1/scrapes = %d (%s), want %d", rec.Code, rec.Body.String(), tc.wantCode)
			}
		})
	}
}
