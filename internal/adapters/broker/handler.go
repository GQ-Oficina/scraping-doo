package broker

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Handler exposes /api/v1/broker/* endpoints that proxy SaaS agent requests to Broker_BE.
type Handler struct {
	client *Client
}

// NewHandler creates a Broker proxy HTTP handler.
func NewHandler(client *Client) *Handler {
	return &Handler{client: client}
}

// Register mounts Broker proxy routes onto the given ServeMux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/broker/state", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		out, err := h.client.GetDiscoveryState(r.Context(), s)
		respond(w, out, err)
	}))
	mux.HandleFunc("PUT /api/v1/broker/search", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		var body struct {
			Search any `json:"search"`
		}
		if err := decodeJSON(w, r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}
		out, err := h.client.SaveSearch(r.Context(), s, body.Search)
		respond(w, out, err)
	}))
	mux.HandleFunc("POST /api/v1/broker/refresh", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		out, err := h.client.Refresh(r.Context(), s)
		respond(w, out, err)
	}))
	mux.HandleFunc("GET /api/v1/broker/contact/{listingId}", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		out, err := h.client.GetContact(r.Context(), s, r.PathValue("listingId"))
		if err != nil {
			writeAPIError(w, err)
			return
		}
		if out == nil {
			writeJSON(w, http.StatusOK, nil)
			return
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /api/v1/broker/follow-up", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		var body struct {
			ListingID string `json:"listingId"`
			Stage     string `json:"stage"`
			Note      string `json:"note"`
		}
		if err := decodeJSON(w, r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}
		out, err := h.client.FollowUp(r.Context(), s, body.ListingID, body.Stage, body.Note)
		respond(w, out, err)
	}))
	mux.HandleFunc("POST /api/v1/broker/import", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		var body struct {
			ItemID         string `json:"itemId"`
			Reviewed       bool   `json:"reviewed"`
			IncludeContact bool   `json:"includeContact"`
		}
		if err := decodeJSON(w, r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}
		out, err := h.client.ImportListing(r.Context(), s, body.ItemID, body.Reviewed, body.IncludeContact)
		respond(w, out, err)
	}))
	mux.HandleFunc("POST /api/v1/broker/verify", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		var body struct {
			PropertyID     string `json:"propertyId"`
			ConfirmedOwner bool   `json:"confirmedOwner"`
		}
		if err := decodeJSON(w, r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}
		out, err := h.client.VerifyListing(r.Context(), s, body.PropertyID, body.ConfirmedOwner)
		respond(w, out, err)
	}))
	mux.HandleFunc("GET /api/v1/broker/match-actions", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		raw, err := h.client.MatchActions(r.Context(), s)
		respondRaw(w, raw, err)
	}))
	mux.HandleFunc("GET /api/v1/broker/collections", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		raw, err := h.client.Collections(r.Context(), s)
		respondRaw(w, raw, err)
	}))
	mux.HandleFunc("POST /api/v1/broker/collections", h.withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		var body map[string]any
		if err := decodeJSON(w, r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
			return
		}
		raw, err := h.client.CreateCollection(r.Context(), s, body)
		respondRaw(w, raw, err)
	}))
}

func (h *Handler) withSession(next func(http.ResponseWriter, *http.Request, Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		token := extractBearer(r.Header.Get("Authorization"))
		if token == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "bearer_required"})
			return
		}
		s, err := h.client.ExchangeSession(r.Context(), token)
		if err != nil {
			writeAPIError(w, err)
			return
		}
		next(w, r, s)
	}
}

func extractBearer(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	return dec.Decode(dst)
}

func respond(w http.ResponseWriter, out any, err error) {
	if err != nil {
		writeAPIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func respondRaw(w http.ResponseWriter, raw json.RawMessage, err error) {
	if err != nil {
		writeAPIError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
