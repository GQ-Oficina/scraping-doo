package apify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

const (
	ProviderYad2     = "yad2"
	ProviderMadlan   = "madlan"
	ProviderHomeless = "homeless"
	defaultMaxItems  = 10
	hardMaxItems     = 100
)

// Runner executes an Apify Actor and returns normalized dataset records.
type Runner interface {
	RunActor(ctx context.Context, actorID string, input map[string]any, maxItems int) ([]map[string]any, RunResult, error)
}

// SourceConfig configures an Apify-backed portal source.
type SourceConfig struct {
	Provider      string
	ActorID       string
	MaxItems      int
	IncludePhones bool
	Runner        Runner
	Guard         *RunGuard
}

// Source adapts a specific Israeli real-estate Apify Actor to domain.StructuredSource.
type Source struct {
	provider      string
	actorID       string
	maxItems      int
	includePhones bool
	runner        Runner
	guard         *RunGuard
}

// NewSource creates an Apify StructuredSource for yad2, madlan, or homeless.
func NewSource(cfg SourceConfig) (*Source, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	switch provider {
	case ProviderYad2, ProviderMadlan, ProviderHomeless:
	default:
		return nil, fmt.Errorf("%w: unsupported apify provider %q", domain.ErrInvalidInput, cfg.Provider)
	}
	if strings.TrimSpace(cfg.ActorID) == "" {
		return nil, fmt.Errorf("%w: actorId is required for %s", domain.ErrProviderUnavailable, provider)
	}
	if cfg.Runner == nil {
		return nil, fmt.Errorf("%w: apify runner is required", domain.ErrProviderUnavailable)
	}
	maxItems := cfg.MaxItems
	if maxItems <= 0 {
		maxItems = defaultMaxItems
	}
	if maxItems > hardMaxItems {
		maxItems = hardMaxItems
	}
	return &Source{
		provider:      provider,
		actorID:       strings.TrimSpace(cfg.ActorID),
		maxItems:      maxItems,
		includePhones: cfg.IncludePhones,
		runner:        cfg.Runner,
		guard:         cfg.Guard,
	}, nil
}

// Name returns the stable provider identifier.
func (s *Source) Name() string { return s.provider }

// MatchesURL reports whether rawURL belongs to this source's portal domain.
func (s *Source) MatchesURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	switch s.provider {
	case ProviderYad2:
		return host == "yad2.co.il" || strings.HasSuffix(host, ".yad2.co.il")
	case ProviderMadlan:
		return host == "madlan.co.il" || strings.HasSuffix(host, ".madlan.co.il")
	case ProviderHomeless:
		return host == "homeless.co.il" || strings.HasSuffix(host, ".homeless.co.il")
	default:
		return false
	}
}

// Validate checks input completeness and guard constraints synchronously before queueing a job.
func (s *Source) Validate(req domain.ScrapeRequest) error {
	if _, _, err := s.buildInput(req); err != nil {
		return err
	}
	if s.guard != nil {
		if err := s.guard.Check(req.AccountID, s.provider); err != nil {
			return err
		}
	}
	return nil
}

// FetchProperties executes the configured Apify Actor and maps dataset items to domain.Property.
func (s *Source) FetchProperties(ctx context.Context, req domain.ScrapeRequest) ([]domain.Property, error) {
	input, maxItems, err := s.buildInput(req)
	if err != nil {
		return nil, err
	}

	release := func(float64) {}
	if s.guard != nil {
		release, err = s.guard.Acquire(req.AccountID, s.provider)
		if err != nil {
			return nil, err
		}
	}

	items, run, runErr := s.runner.RunActor(ctx, s.actorID, input, maxItems)
	release(run.UsageTotalUSD)
	if runErr != nil {
		return nil, runErr
	}

	out := make([]domain.Property, 0, len(items))
	for _, item := range items {
		prop, ok := s.mapItem(item)
		if ok {
			out = append(out, prop)
		}
	}
	return out, nil
}

func (s *Source) buildInput(req domain.ScrapeRequest) (map[string]any, int, error) {
	maxItems := s.maxItems
	if n, ok := filterInt(req.Filters, "maxItems"); ok && n > 0 {
		if n > hardMaxItems {
			n = hardMaxItems
		}
		maxItems = n
	}

	dealType := normalizeDealType(filterString(req.Filters, "deal", "dealType"))
	minPrice, hasMin := filterNumber(req.Filters, "min", "minPrice")
	maxPrice, hasMax := filterNumber(req.Filters, "max", "maxPrice")
	minRooms, hasRooms := filterNumber(req.Filters, "rooms", "minRooms")

	switch s.provider {
	case ProviderYad2:
		startURL := strings.TrimSpace(req.URL)
		if startURL == "" {
			startURL = filterString(req.Filters, "startUrl", "url")
		}
		if startURL == "" {
			area := filterString(req.Filters, "areaCode")
			cityCode := filterString(req.Filters, "cityCode")
			if cityCode == "" {
				return nil, 0, fmt.Errorf("%w: yad2 requires a yad2.co.il url or filters.cityCode", domain.ErrInvalidInput)
			}
			path := "/realestate/forsale"
			priceKey := "price"
			if dealType == "rent" {
				path = "/realestate/rent"
				priceKey = "priceOnly"
			}
			q := url.Values{}
			if area != "" {
				q.Set("area", area)
			}
			q.Set("city", cityCode)
			if hasMin || hasMax {
				minVal := 0
				if hasMin {
					minVal = int(minPrice)
				}
				maxVal := 0
				if hasMax {
					maxVal = int(maxPrice)
				}
				if maxVal > 0 {
					q.Set(priceKey, fmt.Sprintf("%d-%d", minVal, maxVal))
				} else {
					q.Set(priceKey, fmt.Sprintf("%d-", minVal))
				}
			}
			if hasRooms {
				q.Set("rooms", fmt.Sprintf("%g-12", minRooms))
			}
			startURL = "https://www.yad2.co.il" + path + "?" + q.Encode()
		}
		if !s.MatchesURL(startURL) {
			return nil, 0, fmt.Errorf("%w: yad2 url must target yad2.co.il", domain.ErrInvalidInput)
		}
		return map[string]any{
			"startUrls":            []string{startURL},
			"ownerOnly":            true,
			"includePhoneNumbers":  s.includePhones,
			"includeDetails":       true,
			"maxItems":             maxItems,
			"only05Mobile":         false,
			"excludeVirtualPhones": false,
			"deduplicateByOwner":   false,
			"deduplicateByMobile":  false,
			"deduplicateStoreName": "",
			"proxyConfiguration": map[string]any{
				"useApifyProxy":     true,
				"apifyProxyGroups":  []string{"RESIDENTIAL"},
				"apifyProxyCountry": "IL",
			},
		}, maxItems, nil

	case ProviderMadlan:
		if strings.TrimSpace(req.URL) != "" && !s.MatchesURL(req.URL) {
			return nil, 0, fmt.Errorf("%w: madlan url must target madlan.co.il", domain.ErrInvalidInput)
		}
		city := filterString(req.Filters, "city")
		neighbourhood := filterString(req.Filters, "neighbourhood", "neighborhood")
		var parsedMaxRooms float64
		var hasMaxRooms bool
		if strings.TrimSpace(req.URL) != "" {
			parsed := parseMadlanURL(req.URL)
			if city == "" {
				city = parsed.city
			}
			if parsed.dealType != "" && filterString(req.Filters, "deal", "dealType") == "" {
				dealType = parsed.dealType
			}
			if !hasMin && parsed.hasMinPrice {
				minPrice, hasMin = parsed.minPrice, true
			}
			if !hasMax && parsed.hasMaxPrice {
				maxPrice, hasMax = parsed.maxPrice, true
			}
			if !hasRooms && parsed.hasMinRooms {
				minRooms, hasRooms = parsed.minRooms, true
			}
			if parsed.hasMaxRooms {
				parsedMaxRooms, hasMaxRooms = parsed.maxRooms, true
			}
			if neighbourhood == "" {
				neighbourhood = parsed.neighbourhood
			}
		}
		if city == "" {
			return nil, 0, fmt.Errorf("%w: madlan requires a city in the url (e.g. /for-sale/tel-aviv-israel) or filters.city", domain.ErrInvalidInput)
		}
		input := map[string]any{
			"city":                   city,
			"dealType":               dealType,
			"excludeAgents":          true,
			"includeContactMetadata": s.includePhones,
			"maxItems":               maxItems,
			"requireParking":         false,
			"requireElevator":        false,
			"requireBalcony":         false,
			"requireSecureRoom":      false,
			"enrichInsights":         false,
			"includeRentEstimate":    false,
		}
		if hasMin {
			input["minPrice"] = int(minPrice)
		}
		if hasMax {
			input["maxPrice"] = int(maxPrice)
		}
		if hasRooms {
			input["minRooms"] = minRooms
		}
		if hasMaxRooms {
			input["maxRooms"] = parsedMaxRooms
		}
		if neighbourhood != "" {
			input["neighbourhood"] = neighbourhood
		}
		return input, maxItems, nil

	case ProviderHomeless:
		if strings.TrimSpace(req.URL) != "" && !s.MatchesURL(req.URL) {
			return nil, 0, fmt.Errorf("%w: homeless url must target homeless.co.il", domain.ErrInvalidInput)
		}
		city := filterString(req.Filters, "city")
		neighborhood := filterString(req.Filters, "neighborhood", "neighbourhood")
		var parsedMaxRooms float64
		var hasMaxRooms bool
		if strings.TrimSpace(req.URL) != "" {
			parsed := parseHomelessURL(req.URL)
			if city == "" {
				city = parsed.city
			}
			if parsed.dealType != "" && filterString(req.Filters, "deal", "dealType") == "" {
				dealType = parsed.dealType
			}
			if !hasMin && parsed.hasMinPrice {
				minPrice, hasMin = parsed.minPrice, true
			}
			if !hasMax && parsed.hasMaxPrice {
				maxPrice, hasMax = parsed.maxPrice, true
			}
			if !hasRooms && parsed.hasMinRooms {
				minRooms, hasRooms = parsed.minRooms, true
			}
			if parsed.hasMaxRooms {
				parsedMaxRooms, hasMaxRooms = parsed.maxRooms, true
			}
			if neighborhood == "" {
				neighborhood = parsed.neighbourhood
			}
		}
		if city == "" {
			return nil, 0, fmt.Errorf("%w: homeless requires a city in the url (e.g. /sale/city=...) or filters.city", domain.ErrInvalidInput)
		}
		input := map[string]any{
			"cities":         []string{city},
			"dealType":       dealType,
			"listedBy":       "private",
			"includeDetails": true,
			"maxItems":       maxItems,
			"onlyNew":        false,
		}
		if hasMin {
			input["minPrice"] = int(minPrice)
		}
		if hasMax {
			input["maxPrice"] = int(maxPrice)
		}
		if hasRooms {
			input["minRooms"] = minRooms
		}
		if hasMaxRooms {
			input["maxRooms"] = parsedMaxRooms
		}
		if neighborhood != "" {
			input["neighborhood"] = neighborhood
		}
		return input, maxItems, nil

	default:
		return nil, 0, fmt.Errorf("%w: unsupported provider %q", domain.ErrInvalidInput, s.provider)
	}
}

func (s *Source) mapItem(item map[string]any) (domain.Property, bool) {
	switch s.provider {
	case ProviderYad2:
		return mapYad2Item(item)
	case ProviderMadlan:
		return mapMadlanItem(item)
	case ProviderHomeless:
		return mapHomelessItem(item)
	default:
		return domain.Property{}, false
	}
}

func mapYad2Item(item map[string]any) (domain.Property, bool) {
	if b, ok := asBool(item["isPrivateOwner"]); ok && !b {
		return domain.Property{}, false
	}
	if strings.EqualFold(asString(item["merchant"]), "true") {
		return domain.Property{}, false
	}
	extID := asString(item["adNumber"])
	sourceURL := asString(item["url"])
	if extID == "" {
		extID = trailingPathSegment(sourceURL)
	}
	if extID == "" {
		return domain.Property{}, false
	}

	priceCents := parseILSPriceCents(item["priceILS"], item["price"])
	cat := strings.ToLower(asString(item["category"]))
	listingStatus := "מוכר"
	if strings.Contains(cat, "rent") {
		listingStatus = "משכיר"
	}

	attrs := map[string]string{"Country": "IL"}
	if r := firstNonEmptyStr(asString(item["roomsNum"]), asString(item["rooms"])); r != "" {
		attrs["Total Rooms"] = r
	}
	if sqm := firstNonEmptyStr(asString(item["squareMetersNum"]), asString(item["squareMeters"])); sqm != "" {
		attrs["Built Area Sqm"] = sqm
	}

	gen := map[string]string{}
	if f := asString(item["floor"]); f != "" {
		gen["Floor"] = f
	}
	if tf := asString(item["totalFloor"]); tf != "" {
		gen["Building Floors"] = tf
	}
	if feat := asString(item["features"]); feat != "" {
		gen["Interior Features"] = feat
	}

	images := splitPipeURLs(asString(item["images"]))
	name := asString(item["title"])
	if name == "" {
		name = strings.TrimSpace(asString(item["subtitle"]) + " " + asString(item["city"]))
	}

	return domain.Property{
		ExternalID:      extID,
		ExternalSource:  ProviderYad2,
		SourceURL:       sourceURL,
		Name:            name,
		Description:     asString(item["description"]),
		PriceCents:      priceCents,
		Currency:        "ILS",
		PropertyType:    asString(item["subtitle"]),
		ListingStatus:   listingStatus,
		City:            asString(item["city"]),
		Neighborhood:    asString(item["neighborhood"]),
		Latitude:        asString(item["latitude"]),
		Longitude:       asString(item["longitude"]),
		Attributes:      attrs,
		GeneralFeatures: gen,
		ImageURLs:       images,
	}, true
}

func mapMadlanItem(item map[string]any) (domain.Property, bool) {
	if b, ok := asBool(item["hasAgent"]); ok && b {
		return domain.Property{}, false
	}
	if ct := strings.ToLower(asString(item["contactType"])); ct != "" && ct != "private" {
		return domain.Property{}, false
	}
	extID := asString(item["id"])
	sourceURL := asString(item["url"])
	if extID == "" {
		extID = trailingPathSegment(sourceURL)
	}
	if extID == "" {
		return domain.Property{}, false
	}

	listingStatus := "מוכר"
	if strings.EqualFold(asString(item["dealType"]), "rent") {
		listingStatus = "משכיר"
	}

	attrs := map[string]string{"Country": "IL"}
	if r := asString(item["rooms"]); r != "" {
		attrs["Total Rooms"] = r
	}
	if sqm := asString(item["areaSqm"]); sqm != "" {
		attrs["Built Area Sqm"] = sqm
	}

	gen := map[string]string{}
	if f := asString(item["floor"]); f != "" {
		gen["Floor"] = f
	}
	if tf := asString(item["totalFloors"]); tf != "" {
		gen["Building Floors"] = tf
	}
	if pk := asString(item["parking"]); pk != "" && pk != "0" {
		gen["Parking Spaces"] = pk
	}
	if cond := asString(item["condition"]); cond != "" {
		gen["Condition"] = cond
	}
	if vaad := asString(item["vaadBait"]); vaad != "" {
		gen["Association Fee"] = vaad
	}

	var interior, exterior []string
	if isTrue(item["hasElevator"]) {
		interior = append(interior, "elevator")
	}
	if isTrue(item["hasSecureRoom"]) {
		interior = append(interior, "safe room")
	}
	if isTrue(item["hasAirConditioning"]) {
		interior = append(interior, "air conditioning")
	}
	if isTrue(item["isBarrierFree"]) {
		interior = append(interior, "accessible")
	}
	if isTrue(item["isFurnished"]) {
		gen["Furnished"] = "furnished"
	}
	if isTrue(item["hasBalcony"]) || isTrue(item["hasTerrace"]) {
		exterior = append(exterior, "balcony")
	}
	if isTrue(item["hasGarden"]) {
		exterior = append(exterior, "garden")
	}
	if isTrue(item["hasPool"]) {
		gen["Pool Features"] = "pool"
	}
	if len(interior) > 0 {
		gen["Interior Features"] = strings.Join(interior, ", ")
	}
	if len(exterior) > 0 {
		gen["Exterior Features"] = strings.Join(exterior, ", ")
	}

	currency := strings.ToUpper(asString(item["currency"]))
	if currency == "" {
		currency = "ILS"
	}
	city := firstNonEmptyStr(asString(item["cityHebrew"]), asString(item["city"]))
	name := firstNonEmptyStr(asString(item["address"]), strings.TrimSpace(asString(item["propertyType"])+" "+city))

	return domain.Property{
		ExternalID:      extID,
		ExternalSource:  ProviderMadlan,
		SourceURL:       sourceURL,
		Name:            name,
		Description:     asString(item["description"]),
		PriceCents:      parseILSPriceCents(item["price"], nil),
		Currency:        currency,
		PropertyType:    asString(item["propertyType"]),
		ListingStatus:   listingStatus,
		City:            city,
		Neighborhood:    asString(item["neighbourhood"]),
		Zip:             asString(item["zipcode"]),
		YearBuilt:       asString(item["yearBuilt"]),
		FullBathrooms:   asString(item["bathrooms"]),
		Latitude:        asString(item["latitude"]),
		Longitude:       asString(item["longitude"]),
		Attributes:      attrs,
		GeneralFeatures: gen,
		ImageURLs:       asStringSlice(item["images"]),
	}, true
}

func mapHomelessItem(item map[string]any) (domain.Property, bool) {
	if lb := strings.ToLower(asString(item["listedBy"])); lb != "" && lb != "private" {
		return domain.Property{}, false
	}
	extID := asString(item["listingId"])
	sourceURL := asString(item["url"])
	if extID == "" {
		extID = trailingPathSegment(sourceURL)
	}
	if extID == "" {
		return domain.Property{}, false
	}

	listingStatus := "מוכר"
	if strings.EqualFold(asString(item["dealType"]), "rent") {
		listingStatus = "משכיר"
	}

	attrs := map[string]string{"Country": "IL"}
	if r := asString(item["rooms"]); r != "" {
		attrs["Total Rooms"] = r
	}
	if sqm := asString(item["areaM2"]); sqm != "" {
		attrs["Built Area Sqm"] = sqm
	}

	gen := map[string]string{}
	if f := asString(item["floor"]); f != "" {
		gen["Floor"] = f
	}
	if tf := asString(item["floorsInBuilding"]); tf != "" {
		gen["Building Floors"] = tf
	}
	if isTrue(item["hasParking"]) {
		gen["Parking Spaces"] = "1"
	}
	if isTrue(item["isRenovated"]) {
		gen["Condition"] = "renovated"
	}
	if isTrue(item["isFurnished"]) {
		gen["Furnished"] = "furnished"
	}

	interior := asStringSlice(item["features"])
	if isTrue(item["hasElevator"]) {
		interior = append(interior, "elevator")
	}
	if isTrue(item["hasBalcony"]) {
		interior = append(interior, "balcony")
	}
	if isTrue(item["hasSecureRoom"]) {
		interior = append(interior, "safe room")
	}
	if isTrue(item["hasAC"]) {
		interior = append(interior, "air conditioning")
	}
	if isTrue(item["hasStorage"]) {
		interior = append(interior, "storage")
	}
	if len(interior) > 0 {
		gen["Interior Features"] = strings.Join(interior, ", ")
	}

	images := asStringSlice(item["images"])
	if len(images) == 0 {
		if single := asString(item["imageUrl"]); single != "" {
			images = []string{single}
		}
	}

	currency := strings.ToUpper(asString(item["currency"]))
	if currency == "" {
		currency = "ILS"
	}
	city := asString(item["city"])
	propType := firstNonEmptyStr(asString(item["propertyType"]), asString(item["propertyTypeEn"]))
	name := firstNonEmptyStr(asString(item["street"]), strings.TrimSpace(propType+" "+city))

	return domain.Property{
		ExternalID:      extID,
		ExternalSource:  ProviderHomeless,
		SourceURL:       sourceURL,
		Name:            name,
		Description:     asString(item["description"]),
		PriceCents:      parseILSPriceCents(item["price"], nil),
		Currency:        currency,
		PropertyType:    propType,
		ListingStatus:   listingStatus,
		City:            city,
		Neighborhood:    asString(item["neighborhood"]),
		Taxes:           asString(item["propertyTaxBimonthly"]),
		Attributes:      attrs,
		GeneralFeatures: gen,
		ImageURLs:       images,
	}, true
}

func normalizeDealType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "rent", "rental", "משכיר", "להשכרה", "שכירות":
		return "rent"
	default:
		return "buy"
	}
}

type parsedPortalFilters struct {
	city          string
	dealType      string
	neighbourhood string
	minPrice      float64
	hasMinPrice   bool
	maxPrice      float64
	hasMaxPrice   bool
	minRooms      float64
	hasMinRooms   bool
	maxRooms      float64
	hasMaxRooms   bool
}

func parseMadlanURL(rawURL string) parsedPortalFilters {
	var out parsedPortalFilters
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return out
	}

	decodedPath, err := url.PathUnescape(u.Path)
	if err != nil {
		decodedPath = u.Path
	}
	parts := strings.Split(strings.Trim(decodedPath, "/"), "/")
	if len(parts) > 0 {
		switch strings.ToLower(parts[0]) {
		case "for-rent", "rent":
			out.dealType = "rent"
		case "for-sale", "buy", "sale":
			out.dealType = "buy"
		}
	}
	if len(parts) >= 2 && out.dealType != "" {
		slug := strings.TrimSpace(parts[1])
		slug = strings.TrimSuffix(slug, "-israel")
		slug = strings.TrimSuffix(slug, "-ישראל")
		slug = strings.ReplaceAll(slug, "-", " ")
		out.city = strings.TrimSpace(slug)
	}

	q := u.Query()
	applyQueryFilters(&out, q)
	return out
}

func parseHomelessURL(rawURL string) parsedPortalFilters {
	var out parsedPortalFilters
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return out
	}

	rawPath := strings.Trim(u.Path, "/")
	parts := strings.Split(rawPath, "/")
	if len(parts) > 0 {
		switch strings.ToLower(parts[0]) {
		case "rent":
			out.dealType = "rent"
		case "sale", "buy":
			out.dealType = "buy"
		}
	}

	// Homeless encodes search criteria as "$$"-separated key=value tokens in the path,
	// e.g. /sale/city=%D7%A9%D7%93%D7%A8%D7%95%D7%AA$$flong3_1=2200000
	if len(parts) >= 2 {
		tokens := strings.Split(strings.Join(parts[1:], "/"), "$$")
		for _, token := range tokens {
			k, v, ok := strings.Cut(token, "=")
			if !ok {
				continue
			}
			val, err := url.QueryUnescape(v)
			if err != nil {
				val = v
			}
			val = strings.TrimSpace(val)
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "city":
				if val != "" {
					out.city = val
				}
			case "flong3":
				if n, ok := parseNonNegFloat(val); ok && n > 0 {
					out.minPrice, out.hasMinPrice = n, true
				}
			case "flong3_1":
				if n, ok := parseNonNegFloat(val); ok && n > 0 {
					out.maxPrice, out.hasMaxPrice = n, true
				}
			case "neighborhood", "neighbourhood":
				if val != "" {
					out.neighbourhood = val
				}
			}
		}
	}

	applyQueryFilters(&out, u.Query())
	return out
}

func applyQueryFilters(out *parsedPortalFilters, q url.Values) {
	if out.city == "" {
		if c := strings.TrimSpace(q.Get("city")); c != "" {
			out.city = c
		}
	}
	if out.neighbourhood == "" {
		if n := firstNonEmptyStr(q.Get("neighbourhood"), q.Get("neighborhood")); n != "" {
			out.neighbourhood = n
		}
	}
	if !out.hasMinPrice {
		if n, ok := parseNonNegFloat(q.Get("minPrice")); ok {
			out.minPrice, out.hasMinPrice = n, true
		}
	}
	if !out.hasMaxPrice {
		if n, ok := parseNonNegFloat(q.Get("maxPrice")); ok {
			out.maxPrice, out.hasMaxPrice = n, true
		}
	}
	if pr := firstNonEmptyStr(q.Get("price"), q.Get("priceOnly")); pr != "" {
		if lo, hi, ok := parseRange(pr); ok {
			if !out.hasMinPrice && lo > 0 {
				out.minPrice, out.hasMinPrice = lo, true
			}
			if !out.hasMaxPrice && hi > 0 {
				out.maxPrice, out.hasMaxPrice = hi, true
			}
		}
	}
	if !out.hasMinRooms {
		if n, ok := parseNonNegFloat(q.Get("minRooms")); ok {
			out.minRooms, out.hasMinRooms = n, true
		}
	}
	if !out.hasMaxRooms {
		if n, ok := parseNonNegFloat(q.Get("maxRooms")); ok {
			out.maxRooms, out.hasMaxRooms = n, true
		}
	}
	if rr := q.Get("rooms"); rr != "" {
		if lo, hi, ok := parseRange(rr); ok {
			if !out.hasMinRooms && lo > 0 {
				out.minRooms, out.hasMinRooms = lo, true
			}
			if !out.hasMaxRooms && hi > 0 {
				out.maxRooms, out.hasMaxRooms = hi, true
			}
		}
	}
}

func parseNonNegFloat(raw string) (float64, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if cleaned == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func parseRange(raw string) (float64, float64, bool) {
	a, b, ok := strings.Cut(strings.TrimSpace(raw), "-")
	if !ok {
		return 0, 0, false
	}
	var lo, hi float64
	if n, valid := parseNonNegFloat(a); valid {
		lo = n
	}
	if n, valid := parseNonNegFloat(b); valid {
		hi = n
	}
	if lo == 0 && hi == 0 {
		return 0, 0, false
	}
	return lo, hi, true
}

func filterString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := asString(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func filterNumber(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if s := asString(m[k]); s != "" {
			cleaned := strings.ReplaceAll(s, ",", "")
			if n, err := strconv.ParseFloat(cleaned, 64); err == nil && n >= 0 {
				return n, true
			}
		}
	}
	return 0, false
}

func filterInt(m map[string]any, keys ...string) (int, bool) {
	n, ok := filterNumber(m, keys...)
	if !ok {
		return 0, false
	}
	return int(n), true
}

func parseILSPriceCents(primary, fallback any) int64 {
	for _, candidate := range []any{primary, fallback} {
		s := asString(candidate)
		if s == "" {
			continue
		}
		var b strings.Builder
		for _, r := range s {
			if (r >= '0' && r <= '9') || r == '.' {
				b.WriteRune(r)
			}
		}
		if b.Len() == 0 {
			continue
		}
		if n, err := strconv.ParseFloat(b.String(), 64); err == nil && n > 0 {
			return int64(n*100 + 0.5)
		}
	}
	return 0
}

func splitPipeURLs(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
			out = append(out, trimmed)
		}
	}
	return out
}

func asStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s := asString(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}

func asBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(x))
		return b, err == nil
	default:
		return false, false
	}
}

func isTrue(v any) bool {
	b, ok := asBool(v)
	return ok && b
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func trailingPathSegment(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	p := strings.Trim(u.Path, "/")
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	return parts[len(parts)-1]
}
