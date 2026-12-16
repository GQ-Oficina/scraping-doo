package fetcher

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFlareSolverrFetcherBootstrapsSessionAndFetchesDirect(t *testing.T) {
	var solveCalls atomic.Int32
	var targetCalls atomic.Int32
	var gotCookie atomic.Value
	var gotUA atomic.Value

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetCalls.Add(1)
		gotCookie.Store(r.Header.Get("Cookie"))
		gotUA.Store(r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body><h1>real page</h1></body></html>"))
	}))
	defer target.Close()

	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		solveCalls.Add(1)
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1" {
			t.Fatalf("expected /v1 path, got %s", r.URL.Path)
		}

		var req flareSolverrRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Cmd != "request.get" {
			t.Fatalf("expected request.get cmd, got %q", req.Cmd)
		}
		if req.URL != target.URL+"/list" {
			t.Fatalf("expected target url, got %q", req.URL)
		}
		if req.Session != "scrappy" {
			t.Fatalf("expected session name scrappy, got %q", req.Session)
		}
		if req.MaxTimeout != 90000 {
			t.Fatalf("expected maxTimeout 90000, got %d", req.MaxTimeout)
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"status":    200,
				"userAgent": "TestBrowser/1.0",
				"response":  "<html>challenge solved</html>",
				"cookies": []map[string]any{
					{"name": "cf_clearance", "value": "abc123", "domain": ".127.0.0.1", "path": "/"},
					{"name": "other", "value": "nope", "domain": ".example.com", "path": "/"},
				},
			},
		})
	}))
	defer solver.Close()

	f, err := NewFlareSolverrFetcher(FlareSolverrFetcherConfig{
		BaseURL:           solver.URL,
		Timeout:           90 * time.Second,
		Session:           "scrappy",
		HTTPClientTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewFlareSolverrFetcher: %v", err)
	}

	body, err := f.Fetch(context.Background(), target.URL+"/list")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer body.Close()

	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !strings.Contains(string(got), "real page") {
		t.Fatalf("expected real page body, got %q", string(got))
	}

	if solveCalls.Load() != 1 {
		t.Fatalf("expected 1 solve call, got %d", solveCalls.Load())
	}
	if targetCalls.Load() != 1 {
		t.Fatalf("expected 1 target call, got %d", targetCalls.Load())
	}
	if ua, _ := gotUA.Load().(string); ua != "TestBrowser/1.0" {
		t.Fatalf("expected solved user agent, got %q", ua)
	}
	cookie, _ := gotCookie.Load().(string)
	if !strings.Contains(cookie, "cf_clearance=abc123") {
		t.Fatalf("expected cf_clearance cookie, got %q", cookie)
	}
	if strings.Contains(cookie, "other=nope") {
		t.Fatalf("did not expect cookie for other domain, got %q", cookie)
	}

	// Second fetch should reuse cookies and not call FlareSolverr again.
	body2, err := f.Fetch(context.Background(), target.URL+"/list?page=2")
	if err != nil {
		t.Fatalf("second Fetch: %v", err)
	}
	body2.Close()

	if solveCalls.Load() != 1 {
		t.Fatalf("expected FlareSolverr to be called once, got %d", solveCalls.Load())
	}
	if targetCalls.Load() != 2 {
		t.Fatalf("expected 2 target calls, got %d", targetCalls.Load())
	}
}

func TestFlareSolverrFetcherRefreshesOnForbidden(t *testing.T) {
	var solveCalls atomic.Int32
	var targetCalls atomic.Int32

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := targetCalls.Add(1)
		cookie := r.Header.Get("Cookie")
		// First direct attempt uses stale cookie and gets blocked.
		if call == 1 {
			if !strings.Contains(cookie, "cf_clearance=stale") {
				t.Fatalf("expected stale cookie on first attempt, got %q", cookie)
			}
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("forbidden"))
			return
		}
		// Retry after refresh must use new cookie.
		if !strings.Contains(cookie, "cf_clearance=fresh") {
			t.Fatalf("expected refreshed cookie on retry, got %q", cookie)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>ok after refresh</body></html>"))
	}))
	defer target.Close()

	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := solveCalls.Add(1)
		value := "stale"
		if n > 1 {
			value = "fresh"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"status":    200,
				"userAgent": "TestBrowser/2.0",
				"response":  "<html>ok</html>",
				"cookies": []map[string]any{
					{"name": "cf_clearance", "value": value, "domain": ".127.0.0.1", "path": "/"},
				},
			},
		})
	}))
	defer solver.Close()

	f, err := NewFlareSolverrFetcher(FlareSolverrFetcherConfig{
		BaseURL:           solver.URL,
		Timeout:           30 * time.Second,
		Session:           "scrappy",
		HTTPClientTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewFlareSolverrFetcher: %v", err)
	}

	body, err := f.Fetch(context.Background(), target.URL+"/item")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	defer body.Close()

	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !strings.Contains(string(got), "ok after refresh") {
		t.Fatalf("expected refreshed body, got %q", string(got))
	}
	if solveCalls.Load() != 2 {
		t.Fatalf("expected 2 solve calls (bootstrap + refresh), got %d", solveCalls.Load())
	}
	if targetCalls.Load() != 2 {
		t.Fatalf("expected 2 target calls (blocked + retry), got %d", targetCalls.Load())
	}
}
