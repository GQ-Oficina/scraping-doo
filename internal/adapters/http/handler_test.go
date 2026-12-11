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
