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
	// ErrBudgetExceeded indicates a provider cannot run due to a spending cap.
	ErrBudgetExceeded = errors.New("provider budget exceeded")
	// ErrCooldownActive indicates a request is blocked by a cooldown or active run.
	ErrCooldownActive = errors.New("provider cooldown or run already active")
	// ErrProviderUnavailable indicates an upstream provider is unconfigured or unreachable.
	ErrProviderUnavailable = errors.New("provider unavailable")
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
	TotalPages   int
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

// PropertyDraft mirrors the structured real-estate draft stored in PropertyDetail.data.draft.
type PropertyDraft struct {
	Name              string            `json:"name"`
	PublicDescription string            `json:"publicDescription"`
	ListingType       string            `json:"listingType"`
	Category          string            `json:"category"`
	Group             string            `json:"group"`
	Type              string            `json:"type"`
	OwnerContactID    string            `json:"ownerContactId"`
	AssignedToID      string            `json:"assignedToId"`
	AgentsID          []string          `json:"agentsId"`
	AskingPrice       string            `json:"askingPrice"`
	Currency          string            `json:"currency"`
	IsActive          bool              `json:"isActive"`
	CommercialStatus  string            `json:"commercialStatus"`
	PublicationStatus string            `json:"publicationStatus"`
	PublicListing     bool              `json:"publicListing"`
	AIEnabled         bool              `json:"aiEnabled"`
	Channels          []string          `json:"channels"`
	Fields            map[string]any    `json:"fields"`
	Extras            map[string]any    `json:"extras"`
	PhotoDetails      map[string]string `json:"photoDetails"`
}

// PropertyDetailHistoryEntry captures schema/type transition snapshots in PropertyDetail.data.history.
type PropertyDetailHistoryEntry struct {
	At                  string         `json:"at"`
	PreviousType        string         `json:"previousType"`
	PreviousListingType string         `json:"previousListingType"`
	Values              map[string]any `json:"values"`
	PreviousPrice       string         `json:"previousPrice,omitempty"`
	Currency            string         `json:"currency,omitempty"`
}

// StoredProperty matches the JSONB payload stored in public."PropertyDetail".data.
type StoredProperty struct {
	Draft   PropertyDraft                `json:"draft"`
	History []PropertyDetailHistoryEntry `json:"history"`
	Legacy  map[string]any               `json:"legacy"`
}

// PropertyDetailRecord carries the managed real-estate detail and idempotent creationKey.
type PropertyDetailRecord struct {
	CreationKey string
	Data        StoredProperty
}

// ProductRecord mirrors the persistence shape required by public."Product" and public."PropertyDetail".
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
	PropertyDetail *PropertyDetailRecord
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
	URL          string         `json:"url"`
	Provider     string         `json:"provider,omitempty"`
	Filters      map[string]any `json:"filters,omitempty"`
	AccountID    string         `json:"accountId"`
	CategoryID   *string        `json:"categoryId,omitempty"`
	AssignedToID *string        `json:"assignedToId,omitempty"`
	MaxPages     int            `json:"maxPages,omitempty"`
	ScrapeAll    bool           `json:"scrapeAll,omitempty"`
}

// ScrapeJob tracks progress and outcomes for an asynchronous scrape execution.
type ScrapeJob struct {
	ID             string     `json:"id"`
	Provider       string     `json:"provider,omitempty"`
	Status         JobStatus  `json:"status"`
	SourceURL      string     `json:"sourceUrl"`
	AccountID      string     `json:"accountId"`
	TotalResults   int        `json:"totalResults"`
	EstimatedPages int        `json:"estimatedPages"`
	PagesProcessed int        `json:"pagesProcessed"`
	TotalFound     int        `json:"totalFound"`
	Processed      int        `json:"processed"`
	Succeeded      int        `json:"succeeded"`
	Failed         int        `json:"failed"`
	ImagesSaved    int        `json:"imagesSaved"`
	ErrorMessage   string     `json:"errorMessage,omitempty"`
	ItemErrors     []string   `json:"itemErrors,omitempty"`
	PageErrors     []string   `json:"pageErrors,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
}
