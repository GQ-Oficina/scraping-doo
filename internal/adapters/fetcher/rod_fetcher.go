package fetcher

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/go-rod/stealth"
)

// RodFetcherConfig configures a RodFetcher browser session.
type RodFetcherConfig struct {
	// BrowserBin is the path to a Chromium/Chrome binary. When empty, rod uses its default resolution.
	BrowserBin string
	// Headless controls whether the browser runs without a visible window.
	// When nil, it defaults to true.
	Headless *bool
	// Timeout bounds navigation and challenge-wait operations.
	Timeout time.Duration
	// UserAgent is the browser user agent string. When empty, the browser default is used.
	UserAgent string
	// Logger receives diagnostic logs. When nil, logging is disabled.
	Logger *slog.Logger
}

// RodFetcher retrieves rendered HTML using a real Chromium browser via go-rod.
// It is intended for sites protected by JavaScript challenges.
type RodFetcher struct {
	browser   *rod.Browser
	launcher  *launcher.Launcher
	timeout   time.Duration
	userAgent string
	logger    *slog.Logger
}

func normalizeRodFetcherConfig(cfg RodFetcherConfig) RodFetcherConfig {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 45 * time.Second
	}
	cfg.UserAgent = strings.TrimSpace(cfg.UserAgent)
	cfg.BrowserBin = strings.TrimSpace(cfg.BrowserBin)
	if cfg.Headless == nil {
		headless := true
		cfg.Headless = &headless
	}
	return cfg
}

// NewRodFetcher launches a browser and returns a ready-to-use RodFetcher.
// The caller must call Close when the fetcher is no longer needed.
func NewRodFetcher(cfg RodFetcherConfig) (*RodFetcher, error) {
	cfg = normalizeRodFetcherConfig(cfg)

	headless := cfg.Headless != nil && *cfg.Headless
	l := launcher.New().Headless(headless)
	if cfg.BrowserBin != "" {
		l = l.Bin(cfg.BrowserBin)
	}
	// Common flags for containerized Chromium.
	l = l.Set("no-sandbox").
		Set("disable-dev-shm-usage").
		Set("disable-gpu")

	controlURL, err := l.Launch()
	if err != nil {
		l.Kill()
		return nil, fmt.Errorf("launch rod browser: %w", err)
	}

	browser := rod.New().ControlURL(controlURL)
	if err := browser.Connect(); err != nil {
		l.Kill()
		return nil, fmt.Errorf("connect rod browser: %w", err)
	}

	return &RodFetcher{
		browser:   browser,
		launcher:  l,
		timeout:   cfg.Timeout,
		userAgent: cfg.UserAgent,
		logger:    cfg.Logger,
	}, nil
}

// Fetch navigates to targetURL in a new page, waits for Cloudflare-style challenges
// to clear, and returns the rendered HTML.
func (f *RodFetcher) Fetch(ctx context.Context, targetURL string) (io.ReadCloser, error) {
	if f == nil || f.browser == nil {
		return nil, fmt.Errorf("rod fetcher is not initialized")
	}

	fetchCtx, cancel := context.WithTimeout(ctx, f.timeout)
	defer cancel()

	page, err := stealth.Page(f.browser)
	if err != nil {
		return nil, fmt.Errorf("create stealth page for %s: %w", targetURL, err)
	}
	page = page.Context(fetchCtx)
	defer func() {
		_ = page.Close()
	}()

	if f.userAgent != "" {
		if err := page.SetUserAgent(&proto.NetworkSetUserAgentOverride{UserAgent: f.userAgent}); err != nil {
			return nil, fmt.Errorf("set user agent for %s: %w", targetURL, err)
		}
	}

	f.log("rod navigate start", "target_url", targetURL, "headless", f.launcher != nil)
	if err := page.Context(fetchCtx).Navigate(targetURL); err != nil {
		return nil, fmt.Errorf("navigate to %s: %w", targetURL, err)
	}

	// Wait for the initial load event, but do not fail hard if it times out;
	// some challenge pages keep long-lived connections.
	_ = page.Context(fetchCtx).WaitLoad()
	f.logPageState(fetchCtx, page, "after_wait_load", targetURL)

	if err := f.waitForChallengeClear(fetchCtx, page, targetURL); err != nil {
		f.logPageState(fetchCtx, page, "challenge_not_cleared", targetURL)
		f.dumpDebugHTML(page, targetURL, "challenge_not_cleared")
		return nil, err
	}

	html, err := page.Context(fetchCtx).HTML()
	if err != nil {
		return nil, fmt.Errorf("read rendered html for %s: %w", targetURL, err)
	}
	f.dumpDebugHTML(page, targetURL, "success")
	f.log("rod fetch complete", "target_url", targetURL, "html_bytes", len(html))
	return io.NopCloser(strings.NewReader(html)), nil
}

// Close releases browser and launcher resources.
func (f *RodFetcher) Close() error {
	if f == nil {
		return nil
	}
	var firstErr error
	if f.browser != nil {
		if err := f.browser.Close(); err != nil {
			firstErr = fmt.Errorf("close rod browser: %w", err)
		}
	}
	if f.launcher != nil {
		// Kill releases the browser process started by the launcher.
		f.launcher.Kill()
	}
	return firstErr
}

func (f *RodFetcher) waitForChallengeClear(ctx context.Context, page *rod.Page, targetURL string) error {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	attempt := 0
	for {
		attempt++
		challenged, reason, evalErr := isCloudflareChallenge(page)
		state := f.snapshotPageState(page)
		state["target_url"] = targetURL
		state["attempt"] = attempt
		state["challenged"] = challenged
		if reason != "" {
			state["challenge_reason"] = reason
		}
		if evalErr != nil {
			state["eval_error"] = evalErr.Error()
		}
		f.log("rod challenge poll", stateToArgs(state)...)

		if evalErr != nil {
			// If the context is done, report that directly.
			if ctx.Err() != nil {
				return fmt.Errorf("waiting for cloudflare challenge on %s: %w", targetURL, ctx.Err())
			}
			// Transient evaluation errors can happen during navigations; retry.
		} else if !challenged {
			f.log("rod challenge cleared", "target_url", targetURL, "attempt", attempt)
			return nil
		} else {
			// Best-effort: attempt a Turnstile checkbox click if present.
			clicked, detail, clickErr := tryClickTurnstile(page)
			if clickErr != nil {
				f.log("rod turnstile click attempt failed", "target_url", targetURL, "attempt", attempt, "error", clickErr.Error(), "detail", detail)
			} else if clicked {
				f.log("rod turnstile click attempted", "target_url", targetURL, "attempt", attempt, "detail", detail)
			} else {
				f.log("rod turnstile click skipped", "target_url", targetURL, "attempt", attempt, "detail", detail)
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("cloudflare challenge did not clear for %s: %w", targetURL, ctx.Err())
		case <-ticker.C:
		}
	}
}

func (f *RodFetcher) dumpDebugHTML(page *rod.Page, targetURL string, stage string) {
	if page == nil {
		return
	}
	html, err := page.HTML()
	if err != nil {
		f.log("rod debug html dump failed", "target_url", targetURL, "stage", stage, "error", err.Error())
		return
	}
	if err := os.MkdirAll("log", 0o755); err != nil {
		f.log("rod debug html mkdir failed", "error", err.Error())
		return
	}
	name := fmt.Sprintf("log/debug-%s-%d.html", stage, time.Now().UnixNano())
	if err := os.WriteFile(name, []byte(html), 0o644); err != nil {
		f.log("rod debug html write failed", "error", err.Error())
		return
	}
	f.log("rod debug html saved", "target_url", targetURL, "stage", stage, "file", name, "html_bytes", len(html))
}

func (f *RodFetcher) log(msg string, args ...any) {
	if f == nil || f.logger == nil {
		return
	}
	f.logger.Info(msg, args...)
}

func (f *RodFetcher) logPageState(ctx context.Context, page *rod.Page, stage string, targetURL string) {
	if f == nil || f.logger == nil {
		return
	}
	state := f.snapshotPageState(page)
	state["stage"] = stage
	state["target_url"] = targetURL
	if ctx != nil && ctx.Err() != nil {
		state["ctx_error"] = ctx.Err().Error()
	}
	f.log("rod page state", stateToArgs(state)...)
}

func (f *RodFetcher) snapshotPageState(page *rod.Page) map[string]any {
	state := map[string]any{}
	if page == nil {
		state["page"] = "nil"
		return state
	}

	info, err := page.Info()
	if err == nil && info != nil {
		state["page_url"] = info.URL
		state["page_title"] = info.Title
	} else if err != nil {
		state["page_info_error"] = err.Error()
	}

	// Best-effort small diagnostics from the DOM.
	res, err := page.Eval(`() => {
		const bodyText = (document.body && document.body.innerText || '').replace(/\s+/g, ' ').trim();
		const iframes = Array.from(document.querySelectorAll('iframe')).map(f => f.getAttribute('src') || '').slice(0, 5);
		return {
			readyState: document.readyState || '',
			bodyLen: bodyText.length,
			bodySnippet: bodyText.slice(0, 240),
			iframeCount: iframes.length,
			iframeSrcs: iframes,
		};
	}`)
	if err == nil {
		m := res.Value.Map()
		if v, ok := m["readyState"]; ok {
			state["ready_state"] = v.Str()
		}
		if v, ok := m["bodyLen"]; ok {
			state["body_len"] = v.Int()
		}
		if v, ok := m["bodySnippet"]; ok {
			state["body_snippet"] = v.Str()
		}
		if v, ok := m["iframeCount"]; ok {
			state["iframe_count"] = v.Int()
		}
		if v, ok := m["iframeSrcs"]; ok {
			list := v.Arr()
			srcs := make([]string, 0, len(list))
			for _, item := range list {
				srcs = append(srcs, item.Str())
			}
			state["iframe_srcs"] = strings.Join(srcs, " | ")
		}
	} else {
		state["dom_eval_error"] = err.Error()
	}

	return state
}

func truncateForLog(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func stateToArgs(state map[string]any) []any {
	args := make([]any, 0, len(state)*2)
	// stable-ish order for key fields
	keys := []string{"stage", "target_url", "page_url", "page_title", "challenged", "challenge_reason", "attempt", "ready_state", "body_len", "iframe_count", "iframe_srcs", "body_snippet", "ctx_error", "eval_error", "page_info_error", "dom_eval_error", "page"}
	seen := map[string]bool{}
	for _, k := range keys {
		if v, ok := state[k]; ok {
			args = append(args, k, v)
			seen[k] = true
		}
	}
	for k, v := range state {
		if !seen[k] {
			args = append(args, k, v)
		}
	}
	return args
}

func isCloudflareChallenge(page *rod.Page) (bool, string, error) {
	res, err := page.Eval(`() => {
		const title = (document.title || '').toLowerCase();
		const bodyText = (document.body && document.body.innerText || '').toLowerCase();
		const hasTitle = title.includes('just a moment') ||
			title.includes('un momento') ||
			title.includes('one moment');
		const hasChallengeEl = !!(
			document.querySelector('#cf-challenge-running') ||
			document.querySelector('.cf-browser-verification') ||
			document.querySelector('#challenge-form') ||
			document.querySelector('input[name="cf-turnstile-response"]') ||
			document.querySelector('[id^="cf-chl-widget"]') ||
			document.querySelector('script[src*="/cdn-cgi/challenge-platform/h/"]') ||
			document.querySelector('script[src*="orchestrate/chl_page"]')
		);
		const hasText = bodyText.includes('verify you are human') ||
			bodyText.includes('checking your browser') ||
			bodyText.includes('needs to review the security of your connection') ||
			bodyText.includes('performing security verification') ||
			bodyText.includes('verificación de seguridad') ||
			bodyText.includes('no eres un bot') ||
			bodyText.includes('verifica que tú no eres un bot') ||
			bodyText.includes('revisando la seguridad de tu conexión');
		const hasRayId = bodyText.includes('ray id');
		const shortChallengeLike = hasRayId && bodyText.length < 2000 && (hasText || hasTitle);
		const strongChallenge = hasTitle || hasText || shortChallengeLike;
		// Challenge elements (e.g. turnstile widget) can appear on normal pages (login/contact forms).
		// Only treat them as a blocking challenge when the page also looks like a challenge page.
		const elementOnlyBlock = hasChallengeEl && bodyText.length < 2000;
		const reasons = [];
		if (hasTitle) reasons.push('title');
		if (hasText) reasons.push('text');
		if (hasChallengeEl) reasons.push('element');
		if (shortChallengeLike) reasons.push('rayid-short');
		return { challenged: strongChallenge || elementOnlyBlock, reason: reasons.join(',') };
	}`)
	if err != nil {
		return false, "", err
	}
	m := res.Value.Map()
	challenged := false
	reason := ""
	if v, ok := m["challenged"]; ok {
		challenged = v.Bool()
	}
	if v, ok := m["reason"]; ok {
		reason = v.Str()
	}
	return challenged, reason, nil
}

func tryClickTurnstile(page *rod.Page) (bool, string, error) {
	// Cloudflare Turnstile checkbox is commonly rendered inside an iframe.
	// Try DOM iframes first (works when iframe is in light DOM).
	iframes, err := page.Elements("iframe")
	if err == nil {
		for _, frame := range iframes {
			src, _ := frame.Attribute("src")
			if src == nil || !strings.Contains(*src, "challenges.cloudflare.com") {
				continue
			}
			obj, err := frame.Frame()
			if err != nil || obj == nil {
				continue
			}
			clicked, detail := clickTurnstileInFrame(obj)
			if clicked {
				return true, "dom-iframe:" + detail, nil
			}
		}
	}

	seen := []string{}

	// Fallback: inspect browser targets/pages by URL. This can find challenge
	// frames even when the iframe is inside a closed shadow root.
	pages, err := page.Browser().Pages()
	if err == nil {
		for _, p := range pages {
			info, err := p.Info()
			if err != nil || info == nil {
				continue
			}
			seen = append(seen, "page:"+truncateForLog(info.URL, 120))
			if !strings.Contains(info.URL, "challenges.cloudflare.com") && !strings.Contains(info.URL, "turnstile") {
				continue
			}
			clicked, detail := clickTurnstileInFrame(p)
			if clicked {
				return true, "browser-page:" + detail, nil
			}
			return false, "browser-page:found-but-not-clicked:" + detail + " url=" + info.URL, nil
		}
	} else {
		seen = append(seen, "pages_err:"+err.Error())
	}

	// Last fallback: raw CDP targets.
	targets, err := proto.TargetGetTargets{}.Call(page.Browser())
	if err == nil {
		for _, t := range targets.TargetInfos {
			seen = append(seen, fmt.Sprintf("target:%s:%s", t.Type, truncateForLog(t.URL, 120)))
			if !strings.Contains(t.URL, "challenges.cloudflare.com") && !strings.Contains(t.URL, "turnstile") {
				continue
			}
			tp, err := page.Browser().PageFromTarget(t.TargetID)
			if err != nil || tp == nil {
				if err != nil {
					seen = append(seen, "target_open_err:"+err.Error())
				}
				continue
			}
			clicked, detail := clickTurnstileInFrame(tp)
			if clicked {
				return true, "cdp-target:" + detail, nil
			}
			return false, "cdp-target:found-but-not-clicked:" + detail + " url=" + t.URL, nil
		}
	} else {
		seen = append(seen, "targets_err:"+err.Error())
	}

	return false, "no-cloudflare-frame-found seen=" + strings.Join(seen, " || "), nil
}

func clickTurnstileInFrame(frame *rod.Page) (bool, string) {
	// Try specific selectors first.
	selectors := []string{
		"input[type=checkbox]",
		"#challenge-stage input",
		".ctp-checkbox-label",
		"label",
	}
	for _, sel := range selectors {
		el, err := frame.Timeout(500 * time.Millisecond).Element(sel)
		if err != nil || el == nil {
			continue
		}
		if err := el.Click(proto.InputMouseButtonLeft, 1); err == nil {
			return true, "selector:" + sel
		}
	}

	// Fallback: click near the checkbox area (left side of Turnstile widget).
	// Turnstile widget is typically ~300x65 and checkbox sits around x~30,y~32.
	if err := frame.Mouse.MoveLinear(proto.NewPoint(30, 32), 10); err == nil {
		if err := frame.Mouse.Click(proto.InputMouseButtonLeft, 1); err == nil {
			return true, "mouse:30,32"
		}
	}

	// Last resort: click body center.
	body, err := frame.Timeout(500 * time.Millisecond).Element("body")
	if err == nil && body != nil {
		if err := body.Click(proto.InputMouseButtonLeft, 1); err == nil {
			return true, "body"
		}
	}

	return false, "no-click-target"
}
