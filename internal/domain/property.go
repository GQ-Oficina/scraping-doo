package domain

import (
	"errors"
	"time"
)

var (
	// ErrNotFound indicates a requested resource does not exist.
	ErrNotFound = errors.New("resource not found")
	// ErrInvalidInput indicates invalid caller-supplied input.
	ErrInvalidInput = errors.New("invalid input")
)

// ListingItem represents a summary entry extracted from a search results page.
type ListingItem struct {
	ExternalID string
	DetailURL  string
	Title      string
	City       string
	PriceRaw   string
	Type       string
	SqFt       string
	Beds       string
	Baths      string
	ThumbURL   string
}

// ListingPage represents a parsed search results page.
type ListingPage struct {
	TotalResults int
	Items        []ListingItem
	NextPageURL  string
}

// PriceHistoryEntry captures one historical price event on a property detail page.
type PriceHistoryEntry struct {
	Date  string `json:"date"`
	Event string `json:"event"`
}

// Property represents the normalized domain model extracted from a property detail page.
type Property struct {
	ExternalID      string
	ExternalSource  string
	SourceURL       string
	Name            string
	Description     string
	PriceCents      int64 // Stored in integer cents to format decimal strings deterministically.
	Currency        string
	PropertyType    string
	ListingStatus   string
	County          string
	City            string
	Area            string
	Neighborhood    string
	Zip             string
	YearBuilt       string
	Taxes           string
	Bedrooms        string
	FullBathrooms   string
	HalfBathrooms   string
	SqFt            string
	Latitude        string
	Longitude       string
	VirtualTourURL  string
	Attributes      map[string]string
	GeneralFeatures map[string]string
	PriceHistory    []PriceHistoryEntry
	ImageURLs       []string
}

// ProductRecord mirrors the persistence shape required by public."Product".
type ProductRecord struct {
	ID             string
	AccountID      string
	CategoryID     *string
	AssignedToID   *string
	Name           string
	Description    string
	Price          string // Decimal text formatted as "50000000.00".
	SKU            string
	Stock          int
	Currency       string
	Metadata       map[string]any
	Images         []string
	IsActive       bool
	IsDelete       bool
	ExternalID     string
	ExternalSource string
	LastSyncedAt   time.Time
}

// JobStatus represents the lifecycle state of an asynchronous scrape job.
type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
)

// ScrapeRequest defines the input parameters to start a listing scrape job.
type ScrapeRequest struct {
	URL          string  `json:"url"`
	AccountID    string  `json:"accountId"`
	CategoryID   *string `json:"categoryId,omitempty"`
	AssignedToID *string `json:"assignedToId,omitempty"`
	MaxPages     int     `json:"maxPages,omitempty"`
}

// ScrapeJob tracks progress and outcomes for an asynchronous scrape execution.
type ScrapeJob struct {
	ID            string    `json:"id"`
	Status        JobStatus `json:"status"`
	SourceURL     string    `json:"sourceUrl"`
	AccountID     string    `json:"accountId"`
	TotalFound    int       `json:"totalFound"`
	Processed     int       `json:"processed"`
	Succeeded     int       `json:"succeeded"`
	Failed        int       `json:"failed"`
	ImagesSaved   int       `json:"imagesSaved"`
	ErrorMessage  string    `json:"errorMessage,omitempty"`
	ItemErrors    []string  `json:"itemErrors,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
}
