package fetcher

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizeRodFetcherConfigDefaults(t *testing.T) {
	cfg := normalizeRodFetcherConfig(RodFetcherConfig{})

	if cfg.Timeout != 45*time.Second {
		t.Fatalf("expected default timeout 45s, got %s", cfg.Timeout)
	}
	if cfg.Headless == nil || !*cfg.Headless {
		t.Fatalf("expected default headless to be true")
	}
	if cfg.UserAgent != "" {
		t.Fatalf("expected empty user agent, got %q", cfg.UserAgent)
	}
	if cfg.BrowserBin != "" {
		t.Fatalf("expected empty browser bin, got %q", cfg.BrowserBin)
	}
}

func TestNormalizeRodFetcherConfigTrimsAndKeepsValues(t *testing.T) {
	headless := false
	cfg := normalizeRodFetcherConfig(RodFetcherConfig{
		BrowserBin: "  /usr/bin/chromium-browser  ",
		Headless:   &headless,
		Timeout:    10 * time.Second,
		UserAgent:  "  MyAgent/1.0  ",
	})

	if cfg.BrowserBin != "/usr/bin/chromium-browser" {
		t.Fatalf("expected trimmed browser bin, got %q", cfg.BrowserBin)
	}
	if cfg.Headless == nil || *cfg.Headless {
		t.Fatalf("expected headless to remain false")
	}
	if cfg.Timeout != 10*time.Second {
		t.Fatalf("expected timeout 10s, got %s", cfg.Timeout)
	}
	if cfg.UserAgent != "MyAgent/1.0" {
		t.Fatalf("expected trimmed user agent, got %q", cfg.UserAgent)
	}
}

func TestNewRodFetcherInvalidBrowserBin(t *testing.T) {
	headless := true
	_, err := NewRodFetcher(RodFetcherConfig{
		BrowserBin: "/definitely/not/a/browser",
		Headless:   &headless,
		Timeout:    2 * time.Second,
	})
	if err == nil {
		t.Fatalf("expected error for invalid browser bin")
	}
	if !strings.Contains(err.Error(), "launch rod browser") {
		t.Fatalf("expected launch error, got %v", err)
	}
}
