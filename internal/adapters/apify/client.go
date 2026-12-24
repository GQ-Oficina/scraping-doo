package apify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

const (
	defaultBaseURL     = "https://api.apify.com/v2"
	defaultTimeout     = 120 * time.Second
	defaultPollWait    = 2 * time.Second
	maxErrorBodyLength = 512
)

// ClientConfig configures the Apify v2 REST client.
type ClientConfig struct {
	Token   string
	BaseURL string
	Timeout time.Duration
	Client  *http.Client
}

// RunResult summarizes a completed Apify Actor execution.
type RunResult struct {
	ID               string  `json:"id"`
	Status           string  `json:"status"`
	DefaultDatasetID string  `json:"defaultDatasetId"`
	UsageTotalUSD    float64 `json:"usageTotalUsd"`
}

// Client is a minimal HTTP client for executing Apify Actors and reading datasets.
type Client struct {
	token      string
	baseURL    string
	timeout    time.Duration
	httpClient *http.Client
}

// NewClient constructs an Apify REST client.
func NewClient(cfg ClientConfig) (*Client, error) {
	token := strings.TrimSpace(cfg.Token)
	if token == "" {
		return nil, fmt.Errorf("%w: APIFY_TOKEN is required", domain.ErrProviderUnavailable)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("%w: invalid APIFY_BASE_URL", domain.ErrInvalidInput)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	httpClient := cfg.Client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	return &Client{
		token:      token,
		baseURL:    baseURL,
		timeout:    timeout,
		httpClient: httpClient,
	}, nil
}

// RunActor starts an Actor run, waits for completion, and returns its dataset items.
func (c *Client) RunActor(
	ctx context.Context,
	actorID string,
	input map[string]any,
	maxItems int,
) ([]map[string]any, RunResult, error) {
	actorID = strings.TrimSpace(actorID)
	if actorID == "" {
		return nil, RunResult{}, fmt.Errorf("%w: actorId is required", domain.ErrProviderUnavailable)
	}

	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	body, err := json.Marshal(input)
	if err != nil {
		return nil, RunResult{}, fmt.Errorf("marshal apify input: %w", err)
	}

	waitSeconds := int(c.timeout.Seconds())
	if waitSeconds > 60 {
		waitSeconds = 60
	}
	if waitSeconds < 1 {
		waitSeconds = 1
	}

	startPath := fmt.Sprintf("/acts/%s/runs?waitForFinish=%d", url.PathEscape(actorID), waitSeconds)
	run, err := c.doRunRequest(runCtx, http.MethodPost, startPath, body)
	if err != nil {
		return nil, RunResult{}, err
	}

	for run.Status == "READY" || run.Status == "RUNNING" {
		select {
		case <-runCtx.Done():
			return nil, run, fmt.Errorf("%w: apify run timed out", domain.ErrProviderUnavailable)
		case <-time.After(defaultPollWait):
		}
		run, err = c.doRunRequest(runCtx, http.MethodGet, "/actor-runs/"+url.PathEscape(run.ID), nil)
		if err != nil {
			return nil, run, err
		}
	}

	if run.Status != "SUCCEEDED" {
		return nil, run, fmt.Errorf("%w: apify run ended with status %s", domain.ErrProviderUnavailable, run.Status)
	}
	if run.DefaultDatasetID == "" {
		return nil, run, fmt.Errorf("%w: apify run missing dataset id", domain.ErrProviderUnavailable)
	}

	items, err := c.fetchDatasetItems(runCtx, run.DefaultDatasetID, maxItems)
	if err != nil {
		return nil, run, err
	}
	return items, run, nil
}

func (c *Client) doRunRequest(ctx context.Context, method, path string, body []byte) (RunResult, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return RunResult{}, fmt.Errorf("build apify request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return RunResult{}, fmt.Errorf("%w: apify request failed", domain.ErrProviderUnavailable)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return RunResult{}, mapHTTPError(resp.StatusCode, readSnippet(resp.Body))
	}

	var envelope struct {
		Data RunResult `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return RunResult{}, fmt.Errorf("decode apify run response: %w", err)
	}
	return envelope.Data, nil
}

func (c *Client) fetchDatasetItems(ctx context.Context, datasetID string, limit int) ([]map[string]any, error) {
	q := url.Values{}
	q.Set("clean", "true")
	if limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", limit))
	}
	path := fmt.Sprintf("/datasets/%s/items?%s", url.PathEscape(datasetID), q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("build dataset request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: dataset fetch failed", domain.ErrProviderUnavailable)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, mapHTTPError(resp.StatusCode, readSnippet(resp.Body))
	}

	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return nil, fmt.Errorf("decode dataset items: %w", err)
	}
	return items, nil
}

func mapHTTPError(status int, snippet string) error {
	switch status {
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		return fmt.Errorf("%w: apify status %d: %s", domain.ErrBudgetExceeded, status, snippet)
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: apify auth error %d", domain.ErrProviderUnavailable, status)
	case http.StatusBadRequest:
		return fmt.Errorf("%w: apify rejected input (%d): %s", domain.ErrInvalidInput, status, snippet)
	default:
		return fmt.Errorf("%w: apify status %d: %s", domain.ErrProviderUnavailable, status, snippet)
	}
}

func readSnippet(r io.Reader) string {
	b, _ := io.ReadAll(io.LimitReader(r, maxErrorBodyLength))
	return strings.TrimSpace(string(b))
}
