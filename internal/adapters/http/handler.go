package httpadapter

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

// Handler exposes the HTTP API for triggering and inspecting scrape jobs.
type Handler struct {
	service *application.ScrapeService
}

// NewHandler builds an HTTP Handler wired to ScrapeService.
func NewHandler(service *application.ScrapeService) *Handler {
	return &Handler{service: service}
}

// Routes registers all microservice endpoints using Go 1.22+ method routing.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealth)
	mux.HandleFunc("GET /api/v1/providers", h.handleProviders)
	mux.HandleFunc("POST /api/v1/scrapes", h.handleStartScrape)
	mux.HandleFunc("GET /api/v1/scrapes/{id}", h.handleGetScrape)
	return mux
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleProviders(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"providers": h.service.Providers()})
}

func (h *Handler) handleStartScrape(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	var req domain.ScrapeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}

	job, err := h.service.StartScrape(req)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrCooldownActive):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrBudgetExceeded):
			writeError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, domain.ErrProviderUnavailable):
			writeError(w, http.StatusServiceUnavailable, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to enqueue scrape job")
		}
		return
	}

	writeJSON(w, http.StatusAccepted, job)
}

func (h *Handler) handleGetScrape(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	job, err := h.service.GetJob(id)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrNotFound):
			writeError(w, http.StatusNotFound, "scrape job not found")
		default:
			writeError(w, http.StatusInternalServerError, "failed to load scrape job")
		}
		return
	}

	writeJSON(w, http.StatusOK, job)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
