package domain

import (
	"context"
	"io"
)

// HTMLFetcher retrieves raw HTML content for a target URL.
type HTMLFetcher interface {
	Fetch(ctx context.Context, targetURL string) (io.ReadCloser, error)
}

// SiteParser extracts structured listing summaries and property details from HTML.
type SiteParser interface {
	SourceName() string
	ParseListing(r io.Reader, baseURL string) (ListingPage, error)
	ParseProperty(r io.Reader, sourceURL string) (Property, error)
}

// ImageStorage downloads and persists images in object storage (e.g. S3), returning public URLs.
type ImageStorage interface {
	UploadFromURL(ctx context.Context, sourceURL string, keyPrefix string) (string, error)
}

// ProductRepository persists scraped property data into public."Product".
type ProductRepository interface {
	UpsertProduct(ctx context.Context, record ProductRecord) error
}

// JobStore tracks asynchronous scrape jobs in memory or persistent storage.
type JobStore interface {
	Create(job ScrapeJob) error
	Get(id string) (ScrapeJob, error)
	Update(id string, fn func(*ScrapeJob)) error
}

// StructuredSource fetches normalized Property records directly from a JSON/API
// provider (e.g. an Apify Actor or external feed) without HTML parsing.
type StructuredSource interface {
	Name() string
	MatchesURL(rawURL string) bool
	FetchProperties(ctx context.Context, req ScrapeRequest) ([]Property, error)
}

// RequestValidator is an optional interface implemented by StructuredSource
// adapters that want to reject invalid, rate-limited, or over-budget requests
// synchronously before a background job is enqueued.
type RequestValidator interface {
	Validate(req ScrapeRequest) error
}

// ProviderInfo describes a registered scraping source exposed for inspection.
type ProviderInfo struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // "html" | "structured"
}
