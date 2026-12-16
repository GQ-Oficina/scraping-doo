package fetcher

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// FlareSolverrFetcherConfig configures a FlareSolverrFetcher.
type FlareSolverrFetcherConfig struct {
	// BaseURL is the FlareSolverr service base URL (e.g. http://localhost:8191).
	BaseURL string
	// Timeout bounds the FlareSolverr solve request.
	Timeout time.Duration
	// Session is the optional FlareSolverr session name to reuse.
	Session string
	// HTTPClientTimeout bounds direct HTTP fetches that use solved cookies.
	HTTPClientTimeout time.Duration
	// Logger receives diagnostic logs. When nil, logging is disabled.
	Logger *slog.Logger
}

// FlareSolverrFetcher solves Cloudflare challenges via FlareSolverr once, then
// performs direct HTTP requests with the solved cookies and user agent.
type FlareSolverrFetcher struct {
	baseURL    string
	timeout    time.Duration
	session    string
	logger     *slog.Logger
	solver     *http.Client
	httpClient *http.Client

	mu           sync.Mutex
	cookies      []http.Cookie
	userAgent    string
	refreshCount uint64
}

type flareSolverrRequest struct {
	Cmd        string `json:"cmd"`
	URL        string `json:"url"`
	MaxTimeout int    `json:"maxTimeout"`
	Session    string `json:"session,omitempty"`
}

type flareSolverrResponse struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Solution struct {
		Status    int    `json:"status"`
		UserAgent string `json:"userAgent"`
		Response  string `json:"response"`
		Cookies   []struct {
			Name     string `json:"name"`
			Value    string `json:"value"`
			Domain   string `json:"domain"`
			Path     string `json:"path"`
			Secure   bool   `json:"secure"`
			HTTPOnly bool   `json:"httpOnly"`
		} `json:"cookies"`
	} `json:"solution"`
}

// NewFlareSolverrFetcher constructs a FlareSolverrFetcher.
func NewFlareSolverrFetcher(cfg FlareSolverrFetcherConfig) (*FlareSolverrFetcher, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("flaresolverr base url is required")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 90 * time.Second
	}
	if cfg.HTTPClientTimeout <= 0 {
		cfg.HTTPClientTimeout = 30 * time.Second
	}

	return &FlareSolverrFetcher{
		baseURL: baseURL,
		timeout: cfg.Timeout,
		session: strings.TrimSpace(cfg.Session),
		logger:  cfg.Logger,
		solver: &http.Client{
			Timeout: cfg.Timeout + 15*time.Second,
		},
		httpClient: &http.Client{
			Timeout: cfg.HTTPClientTimeout,
		},
	}, nil
}

// Fetch returns HTML for targetURL using FlareSolverr-solved cookies when needed.
func (f *FlareSolverrFetcher) Fetch(ctx context.Context, targetURL string) (io.ReadCloser, error) {
	if f == nil {
		return nil, fmt.Errorf("flaresolverr fetcher is not initialized")
	}

	if err := f.ensureSession(ctx, targetURL, false, 0); err != nil {
		return nil, err
	}

	body, status, err := f.fetchDirect(ctx, targetURL)
	if err != nil {
		return nil, err
	}
	if status == http.StatusOK && !looksLikeCloudflareChallenge(body) {
		f.log("flaresolverr direct fetch ok", "target_url", targetURL, "status", status, "html_bytes", len(body))
		return io.NopCloser(bytes.NewReader(body)), nil
	}

	if !shouldRefreshSession(status, body) {
		return nil, fmt.Errorf("unexpected status %d fetching %s", status, targetURL)
	}

	reason := challengeReason(status, body)
	f.log("flaresolverr direct fetch needs refresh", "target_url", targetURL, "status", status, "reason", reason)

	// Refresh once, deduped: if another goroutine already refreshed after we
	// observed the failure, reuse the new session instead of solving again.
	seenRefresh := f.currentRefreshCount()
	if err := f.ensureSession(ctx, targetURL, true, seenRefresh); err != nil {
		return nil, fmt.Errorf("refresh flaresolverr session for %s: %w", targetURL, err)
	}

	body, status, err = f.fetchDirect(ctx, targetURL)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d fetching %s after flaresolverr refresh", status, targetURL)
	}
	if looksLikeCloudflareChallenge(body) {
		return nil, fmt.Errorf("cloudflare challenge still present for %s after flaresolverr refresh", targetURL)
	}

	f.log("flaresolverr fetch ok after refresh", "target_url", targetURL, "status", status, "html_bytes", len(body))
	return io.NopCloser(bytes.NewReader(body)), nil
}

// Close releases local resources. It is a no-op.
func (f *FlareSolverrFetcher) Close() error {
	return nil
}

func (f *FlareSolverrFetcher) ensureSession(ctx context.Context, targetURL string, force bool, seenRefresh uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !force && len(f.cookies) > 0 && strings.TrimSpace(f.userAgent) != "" {
		return nil
	}
	if force && f.refreshCount != seenRefresh {
		// Another caller already refreshed the session.
		return nil
	}

	cookies, userAgent, err := f.solve(ctx, targetURL)
	if err != nil {
		f.log("flaresolverr session solve failed", "target_url", targetURL, "force_refresh", force, "error", err.Error())
		return err
	}
	if len(cookies) == 0 {
		f.log("flaresolverr session missing cookies", "target_url", targetURL, "force_refresh", force)
		return fmt.Errorf("flaresolverr returned no cookies for %s", targetURL)
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "Mozilla/5.0"
	}

	f.cookies = cookies
	f.userAgent = userAgent
	f.refreshCount++
	f.log("flaresolverr session ready", "target_url", targetURL, "cookie_count", len(cookies))
	return nil
}

func (f *FlareSolverrFetcher) currentRefreshCount() uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refreshCount
}

func (f *FlareSolverrFetcher) solve(ctx context.Context, targetURL string) ([]http.Cookie, string, error) {
	payload := flareSolverrRequest{
		Cmd:        "request.get",
		URL:        targetURL,
		MaxTimeout: int(f.timeout.Milliseconds()),
		Session:    f.session,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("marshal flaresolverr request: %w", err)
	}

	endpoint := f.baseURL + "/v1"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("create flaresolverr request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	f.log("flaresolverr solve start", "target_url", targetURL, "session_configured", f.session != "")

	resp, err := f.solver.Do(req)
	if err != nil {
		f.log("flaresolverr solve request failed", "target_url", targetURL, "error", err.Error())
		return nil, "", fmt.Errorf("call flaresolverr: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		f.log("flaresolverr solve response read failed", "target_url", targetURL, "error", err.Error())
		return nil, "", fmt.Errorf("read flaresolverr response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		f.log("flaresolverr solve bad http status", "target_url", targetURL, "http_status", resp.StatusCode)
		return nil, "", fmt.Errorf("flaresolverr http status %d", resp.StatusCode)
	}

	var fr flareSolverrResponse
	if err := json.Unmarshal(body, &fr); err != nil {
		f.log("flaresolverr solve decode failed", "target_url", targetURL, "error", err.Error())
		return nil, "", fmt.Errorf("decode flaresolverr response: %w", err)
	}
	if fr.Status != "ok" {
		msg := strings.TrimSpace(fr.Message)
		if msg == "" {
			msg = "unknown flaresolverr error"
		}
		f.log("flaresolverr solve rejected", "target_url", targetURL, "status", fr.Status, "message", msg)
		return nil, "", fmt.Errorf("flaresolverr status %q: %s", fr.Status, msg)
	}
	if fr.Solution.Status != 0 && (fr.Solution.Status < 200 || fr.Solution.Status >= 400) {
		f.log("flaresolverr solve upstream error", "target_url", targetURL, "upstream_status", fr.Solution.Status)
		return nil, "", fmt.Errorf("flaresolverr solved with upstream status %d", fr.Solution.Status)
	}

	f.log("flaresolverr solve response ok", "target_url", targetURL, "upstream_status", fr.Solution.Status, "cookie_count", len(fr.Solution.Cookies), "has_user_agent", strings.TrimSpace(fr.Solution.UserAgent) != "")

	target, err := url.Parse(targetURL)
	if err != nil {
		return nil, "", fmt.Errorf("parse target url %s: %w", targetURL, err)
	}
	host := target.Hostname()

	cookies := make([]http.Cookie, 0, len(fr.Solution.Cookies))
	for _, c := range fr.Solution.Cookies {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if !cookieMatchesHost(c.Domain, host) {
			continue
		}
		cookies = append(cookies, http.Cookie{
			Name:     name,
			Value:    c.Value,
			Path:     c.Path,
			Secure:   c.Secure,
			HttpOnly: c.HTTPOnly,
		})
	}

	return cookies, strings.TrimSpace(fr.Solution.UserAgent), nil
}

func (f *FlareSolverrFetcher) fetchDirect(ctx context.Context, targetURL string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("create request for %s: %w", targetURL, err)
	}

	ua, cookieHeader := f.requestHeaders()
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if cookieHeader != "" {
		req.Header.Set("Cookie", cookieHeader)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read response body for %s: %w", targetURL, err)
	}
	return body, resp.StatusCode, nil
}

func (f *FlareSolverrFetcher) requestHeaders() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.cookies) == 0 {
		return f.userAgent, ""
	}
	parts := make([]string, 0, len(f.cookies))
	for _, c := range f.cookies {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return f.userAgent, strings.Join(parts, "; ")
}

func (f *FlareSolverrFetcher) log(msg string, args ...any) {
	if f == nil || f.logger == nil {
		return
	}
	f.logger.Info(msg, args...)
}

func cookieMatchesHost(cookieDomain, host string) bool {
	cookieDomain = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(cookieDomain, ".")))
	host = strings.ToLower(strings.TrimSpace(host))
	if cookieDomain == "" || host == "" {
		return false
	}
	return host == cookieDomain || strings.HasSuffix(host, "."+cookieDomain)
}

func looksLikeCloudflareChallenge(body []byte) bool {
	if len(body) == 0 {
		return false
	}

	sample := body
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	lower := strings.ToLower(string(sample))

	indicators := 0
	for _, marker := range []string{
		"just a moment",
		"un momento",
		"verify you are human",
		"verificación de seguridad",
		"checking your browser",
		"needs to review the security of your connection",
		"ray id",
		"cf-challenge",
		"/cdn-cgi/challenge-platform/",
	} {
		if strings.Contains(lower, marker) {
			indicators++
		}
	}

	// Small pages with challenge markers are almost certainly interstitials.
	if indicators >= 2 {
		return true
	}
	if indicators >= 1 && len(body) < 20000 {
		return true
	}
	return false
}

func shouldRefreshSession(status int, body []byte) bool {
	if status == http.StatusForbidden || status == http.StatusTooManyRequests {
		return true
	}
	return looksLikeCloudflareChallenge(body)
}

func challengeReason(status int, body []byte) string {
	if status == http.StatusForbidden || status == http.StatusTooManyRequests {
		return fmt.Sprintf("http_%d", status)
	}
	if looksLikeCloudflareChallenge(body) {
		return "challenge_body"
	}
	return "unknown"
}
