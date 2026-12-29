package broker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	uuidRegex       = regexp.MustCompile(`(?i)^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$`)
	listingIDRegex  = regexp.MustCompile(`^(?:madlan|yad2|homeless|facebook):[a-zA-Z0-9_-]{1,100}$`)
	followUpStages  = map[string]bool{
		"new": true, "pending": true, "contacted": true, "unanswered": true,
		"interested": true, "visit": true, "discarded": true,
	}
	allowedSyncStates = map[string]bool{
		"started": true, "running": true, "recent": true, "empty": true,
		"budget": true, "unconfigured": true, "unavailable": true,
	}
)

const (
	defaultTimeout        = 30 * time.Second
	minBridgeKeyLength    = 32
	maxFollowUpNoteLength = 500
)

// APIError carries an HTTP status code and safe error code returned to callers.
type APIError struct {
	Status int
	Code   string
}

func (e *APIError) Error() string { return e.Code }

// Session represents a short-lived Broker_BE session exchanged for a SaaS user.
type Session struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	UserID    string `json:"userId"`
	Token     string `json:"token"`
	Aivy      bool   `json:"aivy"`
	ExpiresIn int    `json:"expiresIn"`
}

// Config configures the server-to-server Broker_BE bridge client.
type Config struct {
	Origin     string
	BridgeKey  string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// Client talks to Broker_BE (aivy-api) over HTTPS using the shared bridge key.
type Client struct {
	origin    string
	bridgeKey string
	http      *http.Client
}

// NewClient creates a Broker_BE bridge client. Empty origin/key returns a disabled client.
func NewClient(cfg Config) *Client {
	origin := strings.TrimRight(strings.TrimSpace(cfg.Origin), "/")
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Client{
		origin:    origin,
		bridgeKey: strings.TrimSpace(cfg.BridgeKey),
		http:      hc,
	}
}

// Configured reports whether valid HTTPS origin and bridge key are present.
func (c *Client) Configured() bool {
	if c == nil || c.origin == "" || len(c.bridgeKey) < minBridgeKeyLength {
		return false
	}
	u, err := url.Parse(c.origin)
	return err == nil && u.Scheme == "https" && u.Host != "" &&
		(u.Scheme+"://"+u.Host) == c.origin
}

func (c *Client) assertConfigured() error {
	if !c.Configured() {
		return &APIError{Status: http.StatusServiceUnavailable, Code: "broker_unconfigured"}
	}
	return nil
}

// ExchangeSession exchanges a SaaS Bearer token for a short-lived Broker_BE JWT.
func (c *Client) ExchangeSession(ctx context.Context, saasBearer string) (Session, error) {
	if err := c.assertConfigured(); err != nil {
		return Session{}, err
	}
	saasBearer = strings.TrimSpace(saasBearer)
	if saasBearer == "" {
		return Session{}, &APIError{Status: http.StatusUnauthorized, Code: "bearer_required"}
	}

	raw, status, err := c.do(ctx, http.MethodPost, "real-estate/session", map[string]string{
		"Authorization": "Bearer " + saasBearer,
		"X-Aivy-Bridge": c.bridgeKey,
	}, map[string]any{})
	if err != nil {
		return Session{}, err
	}
	if status < 200 || status >= 300 {
		return Session{}, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}

	var s Session
	if err := json.Unmarshal(raw, &s); err != nil {
		return Session{}, &APIError{Status: http.StatusBadGateway, Code: "bad_response"}
	}
	if !uuidRegex.MatchString(s.ID) || s.Token == "" || !s.Aivy {
		return Session{}, &APIError{Status: http.StatusBadGateway, Code: "invalid_broker_session"}
	}
	return s, nil
}

// GetDiscoveryState reads GET /api/discovery and applies the permanent private-owner filter.
func (c *Client) GetDiscoveryState(ctx context.Context, s Session) (map[string]any, error) {
	data, status, err := c.callJSON(ctx, s, http.MethodGet, "discovery", nil, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	demo, ok := asBool(data["demo"])
	if !ok || demo {
		return nil, &APIError{Status: http.StatusServiceUnavailable, Code: "invalid_feed"}
	}
	rawItems, ok := data["items"].([]any)
	if !ok {
		return nil, &APIError{Status: http.StatusServiceUnavailable, Code: "invalid_feed"}
	}
	items := make([]map[string]any, 0, len(rawItems))
	for _, r := range rawItems {
		if m, ok := r.(map[string]any); ok {
			items = append(items, m)
		}
	}
	data["items"] = FilterPrivateListings(items, false)
	return data, nil
}

// SaveSearch writes PUT /api/discovery/search.
func (c *Client) SaveSearch(ctx context.Context, s Session, search any) (map[string]any, error) {
	data, status, err := c.callJSON(ctx, s, http.MethodPut, "discovery/search", map[string]any{"search": search}, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	return data, nil
}

// Refresh triggers POST /api/discovery/sync and normalizes 409/429/503 sync statuses.
func (c *Client) Refresh(ctx context.Context, s Session) (map[string]any, error) {
	data, status, err := c.callJSON(ctx, s, http.MethodPost, "discovery/sync", map[string]any{}, map[int]bool{
		http.StatusConflict:            true,
		http.StatusTooManyRequests:     true,
		http.StatusServiceUnavailable:  true,
	})
	if err != nil {
		return nil, err
	}
	state := asStr(data["status"])
	if !allowedSyncStates[state] {
		if status >= 400 {
			return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
		}
		return nil, &APIError{Status: http.StatusBadGateway, Code: "unknown_sync_status"}
	}
	return map[string]any{"status": state}, nil
}

// GetContact reads GET /api/discovery/contact?listingId=... (404 returns nil, nil).
func (c *Client) GetContact(ctx context.Context, s Session, listingID string) (map[string]any, error) {
	listingID = strings.TrimSpace(listingID)
	if !listingIDRegex.MatchString(listingID) {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "invalid_listing"}
	}
	path := "discovery/contact?listingId=" + url.QueryEscape(listingID)
	data, status, err := c.callJSON(ctx, s, http.MethodGet, path, nil, map[int]bool{http.StatusNotFound: true})
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	return data, nil
}

// FollowUp posts to POST /api/discovery/contact with v1.1.1 validation.
func (c *Client) FollowUp(ctx context.Context, s Session, listingID, stage, note string) (map[string]any, error) {
	listingID = strings.TrimSpace(listingID)
	stage = strings.TrimSpace(stage)
	if !listingIDRegex.MatchString(listingID) {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "invalid_listing"}
	}
	if !followUpStages[stage] {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "invalid_stage"}
	}
	if len([]rune(note)) > maxFollowUpNoteLength {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "note_too_long"}
	}
	data, status, err := c.callJSON(ctx, s, http.MethodPost, "discovery/contact", map[string]any{
		"listingId": listingID,
		"stage":     stage,
		"note":      note,
	}, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	return data, nil
}

// ImportListing imports a reviewed external private-owner listing, blocking virtual phones.
func (c *Client) ImportListing(ctx context.Context, s Session, itemID string, reviewed, includeContact bool) (map[string]any, error) {
	if !reviewed {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "review_required"}
	}
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "invalid_listing"}
	}

	feed, err := c.GetDiscoveryState(ctx, s)
	if err != nil {
		return nil, err
	}
	items, _ := feed["items"].([]map[string]any)
	var listing map[string]any
	for _, it := range items {
		if asStr(it["id"]) == itemID {
			listing = it
			break
		}
	}
	if listing == nil || asStr(listing["source"]) != "external" || asStr(listing["portal"]) == "" {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "listing_unavailable"}
	}

	// Match AIVY-SaaS v1.1.1: avoid creating duplicate drafts for the same sourceUrl.
	if sourceURL := strings.TrimSpace(asStr(listing["sourceUrl"])); sourceURL != "" {
		props, err := c.listProperties(ctx, s)
		if err != nil {
			return nil, err
		}
		for _, existing := range props {
			if strings.TrimSpace(asStr(existing["sourceUrl"])) == sourceURL {
				return existing, nil
			}
		}
	}

	photos := make([]string, 0)
	if rawPhotos, ok := listing["photos"].([]any); ok {
		for _, p := range rawPhotos {
			if u := asStr(p); u != "" {
				photos = append(photos, u)
			}
		}
	}
	propImage := ""
	if len(photos) > 0 && len(photos[0]) <= 255 {
		propImage = photos[0]
	}

	payload := map[string]any{
		"source":                "external",
		"portal":                listing["portal"],
		"sourceUrl":             listing["sourceUrl"],
		"agentsId":              []string{s.ID},
		"propPlanning":          "",
		"propName":              strings.TrimSpace(asStr(listing["subCategory"]) + " " + asStr(listing["city"])),
		"properBussines":        listing["properBussines"],
		"properStatus":          "מגורים",
		"propTatType":           "מגורים",
		"propertyType":          listing["propertyType"],
		"subCategory":           listing["subCategory"],
		"city":                  listing["city"],
		"neighbord":             asStr(listing["neighbord"]),
		"rooms":                 asStr(listing["rooms"]),
		"builtArea":             asStr(listing["builtArea"]),
		"marketingPrice":        asStr(listing["marketingPrice"]),
		"floorInBuild":          asStr(listing["floorInBuild"]),
		"allCheckBoxesSelected": listing["allCheckBoxesSelected"],
		"propStatusActual":      "אקטואלי",
		"propColor":             "#DCEBE2",
		"dateEntry":             time.Now().UTC().Format("2006-01-02"),
		"propsImages":           map[string]any{"discovery": photos},
		"propImage":             propImage,
	}
	if payload["allCheckBoxesSelected"] == nil {
		payload["allCheckBoxesSelected"] = []any{}
	}

	if includeContact {
		contact, err := c.GetContact(ctx, s, itemID)
		if err != nil {
			return nil, err
		}
		details, _ := contact["details"].(map[string]any)
		phone := asStr(details["phone"])
		phoneType := asStr(details["phoneType"])
		if phone == "" || (phoneType != "direct" && phoneType != "unknown") {
			return nil, &APIError{Status: http.StatusBadRequest, Code: "not_personal_contact"}
		}
		if name := asStr(details["name"]); name != "" {
			payload["ownerName"] = name
		} else {
			payload["ownerName"] = nil
		}
		payload["ownerPhone"] = phone
	}

	data, status, err := c.callJSON(ctx, s, http.MethodPost, "property/newProperty", payload, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	return data, nil
}

// listProperties fetches GET /api/property/propertiesByAgentId/:agentId, ignoring missingFromSaas entries.
func (c *Client) listProperties(ctx context.Context, s Session) ([]map[string]any, error) {
	if err := c.assertConfigured(); err != nil {
		return nil, err
	}
	raw, status, err := c.do(ctx, http.MethodGet, "property/propertiesByAgentId/"+url.PathEscape(s.ID), map[string]string{
		"Authorization": "Bearer " + s.Token,
	}, nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var all []map[string]any
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, &APIError{Status: http.StatusBadGateway, Code: "invalid_properties_response"}
	}
	out := make([]map[string]any, 0, len(all))
	for _, p := range all {
		if missing, ok := asBool(p["missingFromSaas"]); ok && missing {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// VerifyListing calls PUT /api/property/updateProperty/:id after owner confirmation.
func (c *Client) VerifyListing(ctx context.Context, s Session, propertyID string, confirmedOwner bool) (map[string]any, error) {
	if !confirmedOwner {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "owner_confirmation_required"}
	}
	propertyID = strings.TrimSpace(propertyID)
	if !uuidRegex.MatchString(propertyID) {
		return nil, &APIError{Status: http.StatusBadRequest, Code: "broker_uuid_required"}
	}
	data, status, err := c.callJSON(ctx, s, http.MethodPut, "property/updateProperty/"+propertyID, map[string]any{
		"verified":     true,
		"confirmOwner": true,
	}, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	return data, nil
}

// MatchActions reads GET /api/match/actions.
func (c *Client) MatchActions(ctx context.Context, s Session) (json.RawMessage, error) {
	return c.callRaw(ctx, s, http.MethodGet, "match/actions", nil)
}

// Collections reads GET /api/beta.
func (c *Client) Collections(ctx context.Context, s Session) (json.RawMessage, error) {
	return c.callRaw(ctx, s, http.MethodGet, "beta", nil)
}

// CreateCollection posts to POST /api/beta/collections.
func (c *Client) CreateCollection(ctx context.Context, s Session, body map[string]any) (json.RawMessage, error) {
	return c.callRaw(ctx, s, http.MethodPost, "beta/collections", body)
}

func (c *Client) callRaw(ctx context.Context, s Session, method, path string, body any) (json.RawMessage, error) {
	if err := c.assertConfigured(); err != nil {
		return nil, err
	}
	raw, status, err := c.do(ctx, method, path, map[string]string{
		"Authorization": "Bearer " + s.Token,
	}, body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
	}
	return json.RawMessage(raw), nil
}

func (c *Client) callJSON(ctx context.Context, s Session, method, path string, body any, allow map[int]bool) (map[string]any, int, error) {
	if err := c.assertConfigured(); err != nil {
		return nil, 0, err
	}
	raw, status, err := c.do(ctx, method, path, map[string]string{
		"Authorization": "Bearer " + s.Token,
	}, body)
	if err != nil {
		return nil, status, err
	}
	if allow != nil && allow[status] && status == http.StatusNotFound {
		return nil, status, nil
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if status >= 400 && !allow[status] {
			return nil, status, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
		}
		return map[string]any{}, status, nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		if status >= 400 {
			return nil, status, &APIError{Status: status, Code: fmt.Sprintf("broker_%d", status)}
		}
		return nil, status, &APIError{Status: http.StatusBadGateway, Code: "bad_response"}
	}
	return out, status, nil
}

func (c *Client) do(ctx context.Context, method, path string, headers map[string]string, body any) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, 0, &APIError{Status: http.StatusBadRequest, Code: "invalid_input"}
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.origin+"/api/"+path, reader)
	if err != nil {
		return nil, 0, &APIError{Status: http.StatusBadGateway, Code: "bad_request"}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cache-Control", "no-store")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, &APIError{Status: http.StatusBadGateway, Code: "connection_or_timeout_check_state"}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, resp.StatusCode, &APIError{Status: http.StatusBadGateway, Code: "unexpected_redirect"}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, resp.StatusCode, &APIError{Status: http.StatusBadGateway, Code: "bad_response"}
	}
	return data, resp.StatusCode, nil
}

func asStr(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	default:
		return ""
	}
}

func asBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(x))
		return b, err == nil
	default:
		return false, false
	}
}

func writeAPIError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		writeJSON(w, apiErr.Status, map[string]string{"error": apiErr.Code})
		return
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": "broker_error"})
}
