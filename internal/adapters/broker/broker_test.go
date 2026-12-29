package broker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gqsoftware/scrappy-doo/internal/adapters/broker"
)

const (
	testAgentID = "00000000-0000-4000-8000-000000000001"
	testPropID  = "00000000-0000-4000-8000-000000000002"
)

func TestIsPrivateOwnerListing(t *testing.T) {
	cases := []struct {
		name  string
		item  map[string]any
		proof bool
		want  bool
	}{
		{"yad2 valid strict", map[string]any{"portal": "yad2", "isPrivateOwner": true, "merchant": "false"}, true, true},
		{"yad2 merchant string true", map[string]any{"portal": "yad2", "isPrivateOwner": true, "merchant": "true"}, false, false},
		{"madlan valid strict", map[string]any{"portal": "madlan", "contactType": "private", "hasAgent": false}, true, true},
		{"madlan hasAgent true", map[string]any{"portal": "madlan", "contactType": "private", "hasAgent": true}, false, false},
		{"homeless valid strict", map[string]any{"portal": "homeless", "listedBy": "private", "agency": nil}, true, true},
		{"homeless agency present", map[string]any{"portal": "homeless", "listedBy": "private", "agency": "Agency"}, false, false},
		{"facebook normalized allowed without strict proof", map[string]any{"portal": "facebook"}, false, true},
		{"facebook rejected with strict proof without flags", map[string]any{"portal": "facebook"}, true, false},
		{"facebook valid strict with isPrivateOwner", map[string]any{"portal": "facebook", "isPrivateOwner": true}, true, true},
		{"facebook agency rejected", map[string]any{"portal": "facebook", "isPrivateOwner": true, "agency": "Realty"}, false, false},
		{"unknown portal rejected", map[string]any{"portal": "komo"}, false, false},
		{"normalized allowed without strict proof", map[string]any{"portal": "madlan"}, false, true},
		{"normalized rejected with strict proof", map[string]any{"portal": "madlan"}, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := broker.IsPrivateOwnerListing(tc.item, tc.proof); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBrokerClientAndHandler(t *testing.T) {
	bridgeKey := strings.Repeat("k", 32)
	var gotBridgeHeader string
	var gotFollowUpBody map[string]any
	var gotImportBody map[string]any
	var existingProps []map[string]any
	var newPropertyCalls int
	var contactPhoneType = "virtual"

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/real-estate/session":
			gotBridgeHeader = r.Header.Get("X-Aivy-Bridge")
			if r.Header.Get("Authorization") != "Bearer saas-jwt" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":        testAgentID,
				"accountId": "acc-1",
				"userId":    "u-1",
				"token":     "broker-jwt",
				"aivy":      true,
				"expiresIn": 300,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/discovery":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"demo": false,
				"items": []map[string]any{
					{
						"id":             "yad2:ok",
						"portal":         "yad2",
						"source":         "external",
						"sourceUrl":      "https://www.yad2.co.il/item/ok",
						"city":           "שדרות",
						"subCategory":    "דירה",
						"properBussines": "מוכר",
						"isPrivateOwner": true,
						"merchant":       false,
						"photos":         []string{"https://img.yad2.co.il/1.jpg", "https://img.yad2.co.il/2.jpg"},
					},
					{
						"id":             "madlan:agent",
						"portal":         "madlan",
						"source":         "external",
						"hasAgent":       true,
						"contactType":    "agency",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/discovery/sync":
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "budget"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/discovery/contact":
			if r.URL.Query().Get("listingId") == "madlan:missing" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"details": map[string]any{
					"name":      "Owner",
					"phone":     "0520000000",
					"phoneType": contactPhoneType,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/discovery/contact":
			_ = json.NewDecoder(r.Body).Decode(&gotFollowUpBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case r.Method == http.MethodGet && r.URL.Path == "/api/property/propertiesByAgentId/"+testAgentID:
			if existingProps == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(existingProps)
		case r.Method == http.MethodPost && r.URL.Path == "/api/property/newProperty":
			newPropertyCalls++
			_ = json.NewDecoder(r.Body).Decode(&gotImportBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": testPropID})
		case r.Method == http.MethodPut && r.URL.Path == "/api/property/updateProperty/"+testPropID:
			_ = json.NewEncoder(w).Encode(map[string]any{"verified": true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	client := broker.NewClient(broker.Config{
		Origin:     upstream.URL,
		BridgeKey:  bridgeKey,
		HTTPClient: upstream.Client(),
	})
	mux := http.NewServeMux()
	broker.NewHandler(client).Register(mux)

	t.Run("rejects missing bearer token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/broker/state", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("got %d, want 401", rec.Code)
		}
	})

	t.Run("exchanges session with bridge key and filters non-private listings", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/broker/state", nil)
		req.Header.Set("Authorization", "Bearer saas-jwt")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d (%s), want 200", rec.Code, rec.Body.String())
		}
		if gotBridgeHeader != bridgeKey {
			t.Fatalf("missing or wrong X-Aivy-Bridge header")
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("expected no-store cache header")
		}
		var payload struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(payload.Items) != 1 || payload.Items[0]["id"] != "yad2:ok" {
			t.Fatalf("expected only private yad2 item, got %+v", payload.Items)
		}
	})

	t.Run("normalizes 429 budget status from refresh", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/broker/refresh", bytes.NewBufferString(`{}`))
		req.Header.Set("Authorization", "Bearer saas-jwt")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"budget"`) {
			t.Fatalf("got %d (%s), want 200 budget", rec.Code, rec.Body.String())
		}
	})

	t.Run("validates follow-up and blocks virtual contact import", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/broker/follow-up",
			bytes.NewBufferString(`{"listingId":"yad2:ok","stage":"pending","note":"hi"}`))
		req.Header.Set("Authorization", "Bearer saas-jwt")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || gotFollowUpBody["stage"] != "pending" {
			t.Fatalf("follow-up got %d (%s), body=%+v", rec.Code, rec.Body.String(), gotFollowUpBody)
		}

		contactPhoneType = "virtual"
		impReq := httptest.NewRequest(http.MethodPost, "/api/v1/broker/import",
			bytes.NewBufferString(`{"itemId":"yad2:ok","reviewed":true,"includeContact":true}`))
		impReq.Header.Set("Authorization", "Bearer saas-jwt")
		impRec := httptest.NewRecorder()
		mux.ServeHTTP(impRec, impReq)
		if impRec.Code != http.StatusBadRequest || !strings.Contains(impRec.Body.String(), "not_personal_contact") {
			t.Fatalf("expected 400 not_personal_contact, got %d (%s)", impRec.Code, impRec.Body.String())
		}

		contactPhoneType = "direct"
		impReq2 := httptest.NewRequest(http.MethodPost, "/api/v1/broker/import",
			bytes.NewBufferString(`{"itemId":"yad2:ok","reviewed":true,"includeContact":true}`))
		impReq2.Header.Set("Authorization", "Bearer saas-jwt")
		impRec2 := httptest.NewRecorder()
		mux.ServeHTTP(impRec2, impReq2)
		if impRec2.Code != http.StatusOK {
			t.Fatalf("expected 200 direct import, got %d (%s)", impRec2.Code, impRec2.Body.String())
		}
		if gotImportBody["propImage"] != "https://img.yad2.co.il/1.jpg" {
			t.Fatalf("expected propImage set, got %+v", gotImportBody["propImage"])
		}
		if gotImportBody["propColor"] != "#DCEBE2" || gotImportBody["portal"] != "yad2" {
			t.Fatalf("unexpected import metadata: %+v", gotImportBody)
		}
		propsImages, _ := gotImportBody["propsImages"].(map[string]any)
		discoveryPhotos, _ := propsImages["discovery"].([]any)
		if len(discoveryPhotos) != 2 {
			t.Fatalf("expected 2 discovery photos, got %+v", propsImages)
		}
	})

	t.Run("deduplicates import by sourceUrl ignoring missingFromSaas", func(t *testing.T) {
		const dupID = "00000000-0000-4000-8000-000000000099"
		cases := []struct {
			name          string
			props         []map[string]any
			wantID        string
			wantPostCalls int
		}{
			{
				name: "returns existing property without posting",
				props: []map[string]any{
					{"id": dupID, "sourceUrl": "https://www.yad2.co.il/item/ok"},
				},
				wantID:        dupID,
				wantPostCalls: 0,
			},
			{
				name: "ignores missingFromSaas match and imports again",
				props: []map[string]any{
					{"id": dupID, "sourceUrl": "https://www.yad2.co.il/item/ok", "missingFromSaas": true},
				},
				wantID:        testPropID,
				wantPostCalls: 1,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				existingProps = tc.props
				newPropertyCalls = 0
				t.Cleanup(func() { existingProps = nil })

				req := httptest.NewRequest(http.MethodPost, "/api/v1/broker/import",
					bytes.NewBufferString(`{"itemId":"yad2:ok","reviewed":true,"includeContact":false}`))
				req.Header.Set("Authorization", "Bearer saas-jwt")
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("got %d (%s), want 200", rec.Code, rec.Body.String())
				}
				var got map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got["id"] != tc.wantID {
					t.Fatalf("got id %v, want %v", got["id"], tc.wantID)
				}
				if newPropertyCalls != tc.wantPostCalls {
					t.Fatalf("got %d POST newProperty calls, want %d", newPropertyCalls, tc.wantPostCalls)
				}
			})
		}
	})

	t.Run("contact 404 returns null and verify requires confirmedOwner", func(t *testing.T) {
		cReq := httptest.NewRequest(http.MethodGet, "/api/v1/broker/contact/madlan:missing", nil)
		cReq.Header.Set("Authorization", "Bearer saas-jwt")
		cRec := httptest.NewRecorder()
		mux.ServeHTTP(cRec, cReq)
		if cRec.Code != http.StatusOK || strings.TrimSpace(cRec.Body.String()) != "null" {
			t.Fatalf("got %d (%s), want 200 null", cRec.Code, cRec.Body.String())
		}

		s, err := client.ExchangeSession(context.Background(), "saas-jwt")
		if err != nil {
			t.Fatalf("ExchangeSession: %v", err)
		}
		if _, err := client.VerifyListing(context.Background(), s, testPropID, false); err == nil {
			t.Fatal("expected error when confirmedOwner=false")
		}
	})
}
