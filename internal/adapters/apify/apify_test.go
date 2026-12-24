package apify_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/apify"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

func TestClient_RunActorPollsAndFetchesDataset(t *testing.T) {
	var runPolls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/acts/actor-1/runs"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"id":               "run-1",
					"status":           "RUNNING",
					"defaultDatasetId": "ds-1",
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/actor-runs/run-1":
			runPolls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"id":               "run-1",
					"status":           "SUCCEEDED",
					"defaultDatasetId": "ds-1",
					"usageTotalUsd":    0.025,
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/datasets/ds-1/items":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"id": "item-1", "price": 1500000},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, err := apify.NewClient(apify.ClientConfig{
		Token:   "test-token",
		BaseURL: srv.URL,
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	items, run, err := client.RunActor(context.Background(), "actor-1", map[string]any{"city": "Sderot"}, 10)
	if err != nil {
		t.Fatalf("RunActor: %v", err)
	}
	if runPolls == 0 || run.Status != "SUCCEEDED" || run.UsageTotalUSD != 0.025 {
		t.Fatalf("unexpected run summary: polls=%d run=%+v", runPolls, run)
	}
	if len(items) != 1 || items[0]["id"] != "item-1" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestClient_MapsHTTPErrorsToSentinels(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   error
	}{
		{name: "402 maps to budget exceeded", status: http.StatusPaymentRequired, want: domain.ErrBudgetExceeded},
		{name: "429 maps to budget exceeded", status: http.StatusTooManyRequests, want: domain.ErrBudgetExceeded},
		{name: "401 maps to provider unavailable", status: http.StatusUnauthorized, want: domain.ErrProviderUnavailable},
		{name: "400 maps to invalid input", status: http.StatusBadRequest, want: domain.ErrInvalidInput},
		{name: "500 maps to provider unavailable", status: http.StatusInternalServerError, want: domain.ErrProviderUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "err", tc.status)
			}))
			defer srv.Close()

			client, _ := apify.NewClient(apify.ClientConfig{Token: "t", BaseURL: srv.URL, Timeout: 5 * time.Second})
			_, _, err := client.RunActor(context.Background(), "a", map[string]any{}, 5)
			if !errors.Is(err, tc.want) {
				t.Fatalf("status %d: got err %v, want %v", tc.status, err, tc.want)
			}
		})
	}
}

func TestRunGuard_EnforcesConcurrencyCooldownBudgetAndRollover(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	guard := apify.NewRunGuard(apify.GuardConfig{
		MonthlyBudgetCents: 60,
		MaxRunCents:        36,
		Cooldown:           30 * time.Minute,
		Now:                func() time.Time { return now },
	})

	release, err := guard.Acquire("acc-1", "yad2")
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}
	if _, err := guard.Acquire("acc-1", "yad2"); !errors.Is(err, domain.ErrCooldownActive) {
		t.Fatalf("expected active run conflict, got %v", err)
	}

	release(0.12) // Actual spend 12 cents replaces 36-cent reservation.
	if got := guard.ReservedCents(); got != 12 {
		t.Fatalf("ReservedCents = %d, want 12", got)
	}
	if err := guard.Check("acc-1", "yad2"); !errors.Is(err, domain.ErrCooldownActive) {
		t.Fatalf("expected cooldown error, got %v", err)
	}

	now = now.Add(31 * time.Minute)
	if err := guard.Check("acc-1", "yad2"); err != nil {
		t.Fatalf("expected allowed after cooldown, got %v", err)
	}

	release2, err := guard.Acquire("acc-1", "yad2")
	if err != nil {
		t.Fatalf("second Acquire: %v", err)
	}
	release2(0.45) // Total 57 cents; next 36-cent reservation exceeds 60-cent budget.
	now = now.Add(31 * time.Minute)
	if err := guard.Check("acc-1", "yad2"); !errors.Is(err, domain.ErrBudgetExceeded) {
		t.Fatalf("expected budget exceeded, got %v", err)
	}

	// Next calendar month in Asia/Jerusalem resets spend.
	now = time.Date(2027, 1, 1, 0, 1, 0, 0, time.UTC)
	if err := guard.Check("acc-1", "yad2"); err != nil {
		t.Fatalf("expected budget reset next month, got %v", err)
	}
}

type fakeRunner struct {
	gotActor string
	gotInput map[string]any
	items    []map[string]any
	usageUSD float64
}

func (f *fakeRunner) RunActor(_ context.Context, actorID string, input map[string]any, _ int) ([]map[string]any, apify.RunResult, error) {
	f.gotActor = actorID
	f.gotInput = input
	return f.items, apify.RunResult{ID: "r1", Status: "SUCCEEDED", UsageTotalUSD: f.usageUSD}, nil
}

func TestSources_MapRealDatasetShapesAndFilterAgents(t *testing.T) {
	t.Run("yad2 maps private owner and builds URL from codes", func(t *testing.T) {
		runner := &fakeRunner{
			usageUSD: 0.025,
			items: []map[string]any{
				{
					"adNumber":        "82041640",
					"url":             "https://www.yad2.co.il/item/uhfk9rhn",
					"title":           "חללי אגוז 9",
					"subtitle":        "דירה",
					"category":        "realestate/forsale",
					"priceILS":        float64(1250000),
					"city":            "שדרות",
					"neighborhood":    "בן גוריון",
					"roomsNum":        float64(4),
					"squareMetersNum": float64(100),
					"floor":           "1",
					"totalFloor":      "2",
					"isPrivateOwner":  true,
					"merchant":        "false",
					"images":          "https://img.yad2.co.il/1.jpg | https://img.yad2.co.il/2.jpg",
					"contactMobile":   "0500000000", // must not leak into Property
				},
				{
					"adNumber":       "skip-agency",
					"isPrivateOwner": false,
					"merchant":       "true",
				},
			},
		}
		src, err := apify.NewSource(apify.SourceConfig{
			Provider: apify.ProviderYad2,
			ActorID:  "0sEaMZo7MdlEjsqoC",
			Runner:   runner,
		})
		if err != nil {
			t.Fatalf("NewSource: %v", err)
		}
		if !src.MatchesURL("https://www.yad2.co.il/realestate/forsale") {
			t.Fatal("expected MatchesURL to match yad2.co.il")
		}

		props, err := src.FetchProperties(context.Background(), domain.ScrapeRequest{
			Provider:  "yad2",
			AccountID: "acc-1",
			Filters:   map[string]any{"areaCode": "99", "cityCode": "1031", "deal": "משכיר", "max": 8000, "rooms": 3},
		})
		if err != nil {
			t.Fatalf("FetchProperties: %v", err)
		}
		urls, _ := runner.gotInput["startUrls"].([]string)
		if len(urls) != 1 || !strings.Contains(urls[0], "/realestate/rent?") || !strings.Contains(urls[0], "priceOnly=0-8000") {
			t.Fatalf("unexpected yad2 startUrls: %+v", runner.gotInput["startUrls"])
		}
		if runner.gotInput["includePhoneNumbers"] != false {
			t.Fatalf("expected includePhoneNumbers=false by default")
		}
		if len(props) != 1 || props[0].ExternalID != "82041640" || len(props[0].ImageURLs) != 2 {
			t.Fatalf("unexpected mapped yad2 props: %+v", props)
		}
		if props[0].PriceCents != 125000000 || props[0].Attributes["Built Area Sqm"] != "100" {
			t.Fatalf("unexpected price/area: %+v", props[0])
		}
	})

	t.Run("madlan maps private owner and excludes agents", func(t *testing.T) {
		runner := &fakeRunner{
			items: []map[string]any{
				{
					"id":            "ZzYRbffgstq",
					"url":           "https://www.madlan.co.il/listings/ZzYRbffgstq",
					"dealType":      "buy",
					"propertyType":  "flat",
					"city":          "Sderot",
					"cityHebrew":    "שדרות",
					"neighbourhood": "נאות השקמה",
					"address":       "נחל איילון 2, שדרות",
					"price":         float64(1850000),
					"currency":      "ILS",
					"rooms":         float64(5),
					"areaSqm":       float64(132),
					"hasElevator":   true,
					"hasBalcony":    true,
					"hasSecureRoom": true,
					"hasAgent":      false,
					"contactType":   "private",
					"images":        []any{"https://images2.madlan.co.il/1.webp"},
				},
				{
					"id":       "agent-1",
					"hasAgent": true,
				},
			},
		}
		src, _ := apify.NewSource(apify.SourceConfig{
			Provider: apify.ProviderMadlan,
			ActorID:  "OdZazcftQ9ouI628C",
			Runner:   runner,
		})
		props, err := src.FetchProperties(context.Background(), domain.ScrapeRequest{
			Provider:  "madlan",
			AccountID: "acc-1",
			Filters:   map[string]any{"city": "Sderot", "deal": "מוכר", "max": "2200000", "rooms": "3"},
		})
		if err != nil {
			t.Fatalf("FetchProperties: %v", err)
		}
		if runner.gotInput["excludeAgents"] != true || runner.gotInput["dealType"] != "buy" {
			t.Fatalf("unexpected madlan input: %+v", runner.gotInput)
		}
		if len(props) != 1 || props[0].ExternalID != "ZzYRbffgstq" || props[0].PropertyType != "flat" {
			t.Fatalf("unexpected madlan props: %+v", props)
		}
		if !strings.Contains(props[0].GeneralFeatures["Interior Features"], "safe room") {
			t.Fatalf("expected safe room mapped, got %+v", props[0].GeneralFeatures)
		}
	})

	t.Run("homeless maps private owner and skips agency listings", func(t *testing.T) {
		runner := &fakeRunner{
			items: []map[string]any{
				{
					"listingId":     "sale-258341",
					"url":           "https://www.homeless.co.il/sale/viewad,258341.aspx",
					"dealType":      "buy",
					"listedBy":      "private",
					"propertyType":  "דופלקס",
					"city":          "שדרות",
					"neighborhood":  "מוצקין",
					"rooms":         float64(6),
					"areaM2":        float64(163),
					"price":         float64(1800000),
					"currency":      "ILS",
					"hasSecureRoom": true,
					"images":        []any{"https://uploads.homeless.co.il/1.jpeg"},
				},
				{
					"listingId": "agency-1",
					"listedBy":  "agency",
				},
			},
		}
		src, _ := apify.NewSource(apify.SourceConfig{
			Provider: apify.ProviderHomeless,
			ActorID:  "fk6a361mKqRhsHxl3",
			Runner:   runner,
		})
		props, err := src.FetchProperties(context.Background(), domain.ScrapeRequest{
			Provider:  "homeless",
			AccountID: "acc-1",
			Filters:   map[string]any{"city": "Sderot", "deal": "מוכר"},
		})
		if err != nil {
			t.Fatalf("FetchProperties: %v", err)
		}
		if runner.gotInput["listedBy"] != "private" {
			t.Fatalf("unexpected homeless input: %+v", runner.gotInput)
		}
		if len(props) != 1 || props[0].ExternalID != "sale-258341" || props[0].Attributes["Built Area Sqm"] != "163" {
			t.Fatalf("unexpected homeless props: %+v", props)
		}
	})
}

func TestSources_ParseFilteredURLsForMadlanAndHomeless(t *testing.T) {
	t.Run("madlan parses path city, deal, and query ranges", func(t *testing.T) {
		runner := &fakeRunner{}
		src, _ := apify.NewSource(apify.SourceConfig{
			Provider: apify.ProviderMadlan,
			ActorID:  "OdZazcftQ9ouI628C",
			Runner:   runner,
		})
		_, err := src.FetchProperties(context.Background(), domain.ScrapeRequest{
			URL:       "https://www.madlan.co.il/for-rent/tel-aviv-israel?price=4000-9000&rooms=2.5-4",
			AccountID: "acc-1",
		})
		if err != nil {
			t.Fatalf("FetchProperties: %v", err)
		}
		if runner.gotInput["city"] != "tel aviv" || runner.gotInput["dealType"] != "rent" {
			t.Fatalf("unexpected madlan city/deal: %+v", runner.gotInput)
		}
		if runner.gotInput["minPrice"] != 4000 || runner.gotInput["maxPrice"] != 9000 {
			t.Fatalf("unexpected madlan price: %+v", runner.gotInput)
		}
		if runner.gotInput["minRooms"] != 2.5 || runner.gotInput["maxRooms"] != 4.0 {
			t.Fatalf("unexpected madlan rooms: %+v", runner.gotInput)
		}
	})

	t.Run("homeless parses real $$ token URL format", func(t *testing.T) {
		runner := &fakeRunner{}
		src, _ := apify.NewSource(apify.SourceConfig{
			Provider: apify.ProviderHomeless,
			ActorID:  "fk6a361mKqRhsHxl3",
			Runner:   runner,
		})
		_, err := src.FetchProperties(context.Background(), domain.ScrapeRequest{
			URL:       "https://www.homeless.co.il/sale/city=%D7%A9%D7%93%D7%A8%D7%95%D7%AA$$flong3=1000000$$flong3_1=2200000",
			AccountID: "acc-1",
		})
		if err != nil {
			t.Fatalf("FetchProperties: %v", err)
		}
		cities, _ := runner.gotInput["cities"].([]string)
		if len(cities) != 1 || cities[0] != "שדרות" || runner.gotInput["dealType"] != "buy" {
			t.Fatalf("unexpected homeless cities/deal: %+v", runner.gotInput)
		}
		if runner.gotInput["minPrice"] != 1000000 || runner.gotInput["maxPrice"] != 2200000 {
			t.Fatalf("unexpected homeless prices: %+v", runner.gotInput)
		}
	})

	t.Run("rejects madlan URL missing city", func(t *testing.T) {
		src, _ := apify.NewSource(apify.SourceConfig{
			Provider: apify.ProviderMadlan,
			ActorID:  "OdZazcftQ9ouI628C",
			Runner:   &fakeRunner{},
		})
		err := src.Validate(domain.ScrapeRequest{
			URL:       "https://www.madlan.co.il/",
			AccountID: "acc-1",
		})
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})
}
