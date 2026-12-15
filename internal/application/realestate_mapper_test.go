package application_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/repository"
	"github.com/gqsoftware/scrappy-doo/internal/application"
	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

func TestBuildManagedProperty_MapsVariantFieldsExtrasAndPublicMetadata(t *testing.T) {
	listURL := "https://www.myrealtyrealestate.com/index.php?rtype=list&display=Miami"
	detailURL := "https://www.myrealtyrealestate.com/property/43-A12044843-1224-s-venetian-way"
	assigned := "user-agent-1"

	cases := []struct {
		name               string
		assignedToID       *string
		prop               domain.Property
		wantCategory       string
		wantGroup          string
		wantType           string
		wantListingType    string
		wantPubStatus      string
		wantCommercial     string
		wantIsActive       bool
		wantPresentFields  []string
		wantAbsentFields   []string
		wantAreaSqm        float64
		wantExtraBoolTrue  []string
		wantExtraStyle     string
	}{
		{
			name:         "residential landed house published with exact typed fields and extras",
			assignedToID: &assigned,
			prop: domain.Property{
				ExternalID:     "A12044843",
				ExternalSource: "myrealtyrealestate.com",
				SourceURL:      detailURL,
				Name:           "1224 S Venetian Way, Miami, FL, 33139",
				Description:    "Waterfront luxury estate with elevator, gym, pool, garden and terrace.",
				PriceCents:     5000000000,
				Currency:       "USD",
				PropertyType:   "Single Family",
				ListingStatus:  "Active",
				City:           "Miami",
				Neighborhood:   "San Marco",
				Zip:            "33139",
				YearBuilt:      "2026",
				Taxes:          "$ 184942",
				Bedrooms:       "6",
				FullBathrooms:  "6",
				HalfBathrooms:  "2",
				SqFt:           "9416",
				Latitude:       "25.7898454",
				Longitude:      "-80.1705309",
				GeneralFeatures: map[string]string{
					"Lot Size Square Feet": "13382",
					"Cooling":              "Central Air",
					"Development Status":   "New Construction",
					"Architectural Style":  "Contemporary, Detached, Two Story",
					"Stories Count":        "2",
					"Garage Spaces":        "2",
					"Pool Features":        "In Ground, Pool",
					"Security Features":    "Security Gate",
					"Listing Terms":        "Cash, Conventional",
				},
				ImageURLs: []string{"https://cdn.example.com/1.webp"},
			},
			wantCategory:    "RESIDENTIAL",
			wantGroup:       "LANDED_HOUSE",
			wantType:        "LANDED_HOUSE_UNIT",
			wantListingType: "SALE",
			wantPubStatus:   "PUBLISHED",
			wantCommercial:  "AVAILABLE",
			wantIsActive:    true,
			wantPresentFields: []string{
				"location.countryCode", "location.city", "location.neighborhood",
				"location.street", "location.houseNumber", "location.postalCode",
				"location.latitude", "location.longitude", "location.publicPrecision",
				"bedrooms", "bathrooms", "toilets", "builtAreaSqm", "constructionYear",
				"condition", "parkingSpaces", "levels", "unitPosition", "features",
			},
			wantAbsentFields:  []string{"floor", "floorsInBuilding", "apartmentsInBuilding", "balconyAreaSqm", "usableAreaSqm", "netPlotAreaSqm"},
			wantAreaSqm:       874.78,
			wantExtraBoolTrue: []string{"hasPool", "hasGarden", "hasGym", "elevator", "terraceBalcony", "security24h", "acceptsMortgage"},
			wantExtraStyle:    "MODERNO",
		},
		{
			name:         "residential apartment draft excludes LND-only fields",
			assignedToID: nil,
			prop: domain.Property{
				ExternalID:     "A12064500",
				ExternalSource: "myrealtyrealestate.com",
				SourceURL:      detailURL,
				Name:           "300 Biscayne Blvd Way 6301, Miami, FL",
				Description:    "Penthouse with HOA and balcony",
				PriceCents:     7500000000,
				Currency:       "USD",
				PropertyType:   "Condos",
				ListingStatus:  "Pending",
				City:           "Miami",
				YearBuilt:      "2022",
				Bedrooms:       "7",
				FullBathrooms:  "12",
				SqFt:           "19868",
				GeneralFeatures: map[string]string{
					"Floor":               "63",
					"Building Floors":     "65",
					"Balcony Area":        "1000",
					"Architectural Style": "Detached, High Rise",
					"Community Features":  "HOA",
				},
				ImageURLs: []string{"https://cdn.example.com/1.webp"},
			},
			wantCategory:    "RESIDENTIAL",
			wantGroup:       "APARTMENT",
			wantType:        "APARTMENT_STANDARD",
			wantListingType: "SALE",
			wantPubStatus:   "DRAFT",
			wantCommercial:  "RESERVED",
			wantIsActive:    false,
			wantPresentFields: []string{
				"bedrooms", "bathrooms", "builtAreaSqm", "floor", "floorsInBuilding", "balconyAreaSqm",
			},
			wantAbsentFields: []string{"unitPosition", "basementAreaSqm", "usableAreaSqm", "netPlotAreaSqm"},
			wantAreaSqm:      1845.8,
		},
		{
			name:         "commercial rental populates rental fields and excludes residential fields",
			assignedToID: &assigned,
			prop: domain.Property{
				ExternalID:     "C900",
				ExternalSource: "myrealtyrealestate.com",
				SourceURL:      detailURL,
				Name:           "500 Brickell Ave, Miami, FL",
				Description:    "Retail shop with elevator and loading dock access",
				PriceCents:     1200000,
				Currency:       "USD",
				PropertyType:   "Commercial Rentals",
				ListingStatus:  "Active",
				City:           "Miami",
				SqFt:           "2000",
				YearBuilt:      "2018",
				GeneralFeatures: map[string]string{
					"Cooling":          "Central Air",
					"Rental Period":    "Month",
					"Security Deposit": "24000",
					"Association Fee":  "500",
					"Available Date":   "2027-01-15",
				},
				ImageURLs: []string{"https://cdn.example.com/1.webp"},
			},
			wantCategory:    "COMMERCIAL",
			wantGroup:       "RETAIL_SERVICES",
			wantType:        "RETAIL_SERVICES_SHOP",
			wantListingType: "RENT",
			wantPubStatus:   "PUBLISHED",
			wantCommercial:  "AVAILABLE",
			wantIsActive:    true,
			wantPresentFields: []string{
				"builtAreaSqm", "usableAreaSqm", "constructionYear",
				"rentalPeriod", "deposit", "maintenanceFee", "availableFrom", "features",
			},
			wantAbsentFields: []string{"bedrooms", "bathrooms", "toilets", "rooms", "unitPosition", "netPlotAreaSqm"},
			wantAreaSqm:      185.81,
		},
		{
			name:         "plot land uses netPlotAreaSqm and excludes residential fields",
			assignedToID: &assigned,
			prop: domain.Property{
				ExternalID:     "L100",
				ExternalSource: "myrealtyrealestate.com",
				SourceURL:      detailURL,
				Name:           "301 SW 8th St, Miami, FL",
				Description:    "Prime urban lot with zoning plan",
				PriceCents:     6800000000,
				Currency:       "USD",
				PropertyType:   "Land",
				ListingStatus:  "Active",
				City:           "Miami",
				GeneralFeatures: map[string]string{
					"Lot Size Square Feet": "13382",
					"Zoning Description":   "0100",
				},
				ImageURLs: []string{"https://cdn.example.com/1.webp"},
			},
			wantCategory:      "PLOT",
			wantGroup:         "PLOT",
			wantType:          "PLOT_BUILDABLE",
			wantListingType:   "SALE",
			wantPubStatus:     "PUBLISHED",
			wantCommercial:    "AVAILABLE",
			wantIsActive:      true,
			wantPresentFields: []string{"netPlotAreaSqm", "grossPlotAreaSqm", "features"},
			wantAbsentFields:  []string{"bedrooms", "bathrooms", "builtAreaSqm", "usableAreaSqm", "constructionYear"},
			wantAreaSqm:       1243.23,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockRepo{}
			svc := application.NewScrapeService(
				context.Background(),
				&stubFetcher{pages: map[string]string{listURL: "list", detailURL: "detail"}},
				&stubParser{
					listing: domain.ListingPage{
						Items: []domain.ListingItem{{ExternalID: tc.prop.ExternalID, DetailURL: detailURL}},
					},
					props: map[string]domain.Property{detailURL: tc.prop},
				},
				&stubStorage{},
				repo,
				repository.NewMemoryJobStore(),
				nil,
				application.ServiceConfig{},
			)

			job, err := svc.StartScrape(domain.ScrapeRequest{
				URL:          listURL,
				AccountID:    "acc-1",
				AssignedToID: tc.assignedToID,
			})
			if err != nil {
				t.Fatalf("StartScrape: %v", err)
			}
			svc.Wait()

			finalJob, _ := svc.GetJob(job.ID)
			if finalJob.Status != domain.JobStatusCompleted {
				t.Fatalf("job status = %s (%s)", finalJob.Status, finalJob.ErrorMessage)
			}

			rec := repo.records[0]
			if rec.IsActive != tc.wantIsActive {
				t.Errorf("IsActive = %v, want %v", rec.IsActive, tc.wantIsActive)
			}
			if rec.Metadata["propertySchemaVersion"] != 1 {
				t.Errorf("propertySchemaVersion = %v, want 1", rec.Metadata["propertySchemaVersion"])
			}
			if rec.Metadata["category"] != tc.wantCategory || rec.Metadata["group"] != tc.wantGroup || rec.Metadata["type"] != tc.wantType {
				t.Errorf("classification = %v/%v/%v, want %s/%s/%s",
					rec.Metadata["category"], rec.Metadata["group"], rec.Metadata["type"],
					tc.wantCategory, tc.wantGroup, tc.wantType)
			}
			if rec.Metadata["listingType"] != tc.wantListingType || rec.Metadata["publicationStatus"] != tc.wantPubStatus || rec.Metadata["commercialStatus"] != tc.wantCommercial {
				t.Errorf("statuses = %v/%v/%v", rec.Metadata["listingType"], rec.Metadata["publicationStatus"], rec.Metadata["commercialStatus"])
			}
			if rec.Metadata["squareMeters"] != tc.wantAreaSqm {
				t.Errorf("squareMeters = %v, want %v", rec.Metadata["squareMeters"], tc.wantAreaSqm)
			}

			if rec.PropertyDetail == nil {
				t.Fatal("expected non-nil PropertyDetail")
			}
			draft := rec.PropertyDetail.Data.Draft
			for _, k := range tc.wantPresentFields {
				if _, ok := draft.Fields[k]; !ok {
					t.Errorf("expected draft.Fields[%q] to be present", k)
				}
			}
			for _, k := range tc.wantAbsentFields {
				if v, ok := draft.Fields[k]; ok {
					t.Errorf("expected draft.Fields[%q] to be absent for variant, got %v", k, v)
				}
			}
			for _, k := range tc.wantExtraBoolTrue {
				if v, ok := draft.Extras[k].(bool); !ok || !v {
					t.Errorf("expected draft.Extras[%q] = true, got %v", k, draft.Extras[k])
				}
			}
			if tc.wantExtraStyle != "" && draft.Extras["style"] != tc.wantExtraStyle {
				t.Errorf("draft.Extras[style] = %v, want %s", draft.Extras["style"], tc.wantExtraStyle)
			}

			// Verify JSON roundtrip preserves integer/numeric types (not strings) in draft.fields.
			encoded, err := json.Marshal(rec.PropertyDetail.Data)
			if err != nil {
				t.Fatalf("marshal StoredProperty: %v", err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(encoded, &decoded); err != nil {
				t.Fatalf("unmarshal StoredProperty: %v", err)
			}
			fieldsMap := decoded["draft"].(map[string]any)["fields"].(map[string]any)
			if lat, ok := fieldsMap["location.latitude"]; ok {
				if _, isNum := lat.(float64); !isNum {
					t.Errorf("location.latitude should serialize as JSON number, got %T", lat)
				}
			}
			if beds, ok := fieldsMap["bedrooms"]; ok {
				if _, isNum := beds.(float64); !isNum {
					t.Errorf("bedrooms should serialize as JSON number, got %T", beds)
				}
			}
		})
	}
}
