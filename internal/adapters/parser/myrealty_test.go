package parser_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/parser"
)

func TestParseListing_FixturesAndEdgeCases(t *testing.T) {
	realFixturePath := filepath.Join("..", "..", "..", "pagina_list", "Multi-Family, Single Family, Condos, Townhouse in Miami FL.html")

	t.Run("real saved listing snapshot", func(t *testing.T) {
		f, err := os.Open(realFixturePath)
		if err != nil {
			t.Fatalf("open fixture %s: %v", realFixturePath, err)
		}
		defer f.Close()

		p := parser.NewMyRealtyParser()
		baseURL := "https://www.myrealtyrealestate.com/index.php?advanced=1&rtype=map&display=Miami"
		got, err := p.ParseListing(f, baseURL)
		if err != nil {
			t.Fatalf("ParseListing error: %v", err)
		}

		if got.TotalResults != 1327 {
			t.Fatalf("expected TotalResults 1327, got %d", got.TotalResults)
		}
		if len(got.Items) != 24 {
			t.Fatalf("expected 24 deduplicated items, got %d", len(got.Items))
		}
		if !strings.Contains(got.NextPageURL, "page=2") {
			t.Fatalf("expected NextPageURL with page=2, got %q", got.NextPageURL)
		}

		first := got.Items[0]
		if first.ExternalID != "A12064500" {
			t.Errorf("first ExternalID = %q, want A12064500", first.ExternalID)
		}
		if first.PriceRaw != "$75,000,000" {
			t.Errorf("first PriceRaw = %q, want $75,000,000", first.PriceRaw)
		}
		if first.Beds != "7" || first.Baths != "12" {
			t.Errorf("first rooms = %s beds / %s baths, want 7 / 12", first.Beds, first.Baths)
		}
	})

	t.Run("deduplicates repeated cards and handles disabled next page", func(t *testing.T) {
		html := `
		<strong class="results-count">2</strong>
		<div class="paginationjs-next disabled" data-num="2"><a href=""></a></div>
		<div id="map-listings-container">
			<div class="card">
				<div class="card-actions" id="43_A1"><a id="mapListingDetailsLink" href="/property/43-A1-test">View</a></div>
			</div>
			<div class="card">
				<div class="card-actions" id="43_A1"><a id="mapListingDetailsLink" href="/property/43-A1-test">View</a></div>
			</div>
		</div>`

		p := parser.NewMyRealtyParser()
		got, err := p.ParseListing(strings.NewReader(html), "https://www.myrealtyrealestate.com/index.php")
		if err != nil {
			t.Fatalf("ParseListing error: %v", err)
		}
		if len(got.Items) != 1 {
			t.Fatalf("expected 1 deduplicated item, got %d", len(got.Items))
		}
		if got.Items[0].DetailURL != "https://www.myrealtyrealestate.com/property/43-A1-test" {
			t.Errorf("unexpected resolved DetailURL: %q", got.Items[0].DetailURL)
		}
		if got.NextPageURL != "" {
			t.Errorf("expected empty NextPageURL when disabled, got %q", got.NextPageURL)
		}
	})
}

func TestParseProperty_SavedSnapshot(t *testing.T) {
	realFixturePath := filepath.Join("..", "..", "..", "pagina_item", "1224 S Venetian Way, Miami, FL, 33139 - Photos, Videos & More!.html")
	f, err := os.Open(realFixturePath)
	if err != nil {
		t.Fatalf("open fixture %s: %v", realFixturePath, err)
	}
	defer f.Close()

	p := parser.NewMyRealtyParser()
	prop, err := p.ParseProperty(f, "https://www.myrealtyrealestate.com/property/43-A12044843-1224-s-venetian-way-miami-FL-33139")
	if err != nil {
		t.Fatalf("ParseProperty error: %v", err)
	}

	if prop.ExternalID != "A12044843" {
		t.Errorf("ExternalID = %q, want A12044843", prop.ExternalID)
	}
	if prop.PriceCents != 5000000000 {
		t.Errorf("PriceCents = %d, want 5000000000", prop.PriceCents)
	}
	if prop.Bedrooms != "6" || prop.FullBathrooms != "6" || prop.SqFt != "9416" {
		t.Errorf("unexpected dimensions: beds=%q baths=%q sqft=%q", prop.Bedrooms, prop.FullBathrooms, prop.SqFt)
	}
	if len(prop.ImageURLs) != 14 {
		t.Errorf("expected 14 gallery images, got %d", len(prop.ImageURLs))
	}
	if len(prop.PriceHistory) != 2 {
		t.Errorf("expected 2 price history rows, got %d", len(prop.PriceHistory))
	}
	if prop.GeneralFeatures["County"] != "Miami-Dade" {
		t.Errorf("expected County=Miami-Dade in GeneralFeatures, got %q", prop.GeneralFeatures["County"])
	}
	if prop.Description == "" {
		t.Error("expected non-empty Description")
	}
}

func TestParsePriceToCents(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantCents int64
		wantOK    bool
	}{
		{name: "formatted integer currency", raw: "$ 50,000,000", wantCents: 5000000000, wantOK: true},
		{name: "with two decimals", raw: "$1,250,000.75", wantCents: 125000075, wantOK: true},
		{name: "with one decimal", raw: "$99.5", wantCents: 9950, wantOK: true},
		{name: "empty input", raw: "N/A", wantCents: 0, wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parser.ParsePriceToCents(tc.raw)
			if ok != tc.wantOK || got != tc.wantCents {
				t.Fatalf("ParsePriceToCents(%q) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.wantCents, tc.wantOK)
			}
		})
	}
}
