package application

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

const sqFtToSqM = 0.09290304

var (
	houseNumberStreetPattern = regexp.MustCompile(`^(\d+[A-Za-z0-9-]*)\s+(.+)$`)
	isoDatePattern           = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2})\b`)
	currencyNumPattern       = regexp.MustCompile(`[\d,]+(?:\.\d+)?`)
)

type propertyClassification struct {
	category   string
	group      string
	typeName   string
	legacyType string
	variant    string
}

var privateFieldKeys = map[string]bool{
	"location.street":          true,
	"location.houseNumber":     true,
	"location.entrance":        true,
	"location.unit":            true,
	"location.postalCode":      true,
	"location.accessReference": true,
	"location.latitude":        true,
	"location.longitude":       true,
	"location.publicPrecision": true,
	"internalNotes":            true,
}

var universalFields = map[string]bool{
	"location.countryCode":     true,
	"location.city":            true,
	"location.neighborhood":    true,
	"location.street":          true,
	"location.houseNumber":     true,
	"location.postalCode":      true,
	"location.latitude":        true,
	"location.longitude":       true,
	"location.publicPrecision": true,
	"rentalPeriod":             true,
	"deposit":                  true,
	"maintenanceFee":           true,
	"maintenancePeriod":        true,
	"minimumRentalPeriod":      true,
	"availableFrom":            true,
}

var variantAllowedFields = map[string]map[string]bool{
	"APT": {
		"rooms": true, "bedrooms": true, "bathrooms": true, "toilets": true,
		"builtAreaSqm": true, "gardenAreaSqm": true, "balconyAreaSqm": true,
		"floor": true, "floorsInBuilding": true, "apartmentsInBuilding": true,
		"levels": true, "condition": true, "constructionYear": true,
		"parkingSpaces": true, "features": true,
	},
	"LND": {
		"rooms": true, "bedrooms": true, "bathrooms": true, "toilets": true,
		"builtAreaSqm": true, "gardenAreaSqm": true, "basementAreaSqm": true,
		"levels": true, "condition": true, "unitPosition": true,
		"constructionYear": true, "parkingSpaces": true, "features": true,
	},
	"RETAIL": {
		"builtAreaSqm": true, "usableAreaSqm": true, "floor": true,
		"condition": true, "constructionYear": true, "parkingSpaces": true, "features": true,
	},
	"OFFICE": {
		"builtAreaSqm": true, "usableAreaSqm": true, "floor": true,
		"condition": true, "constructionYear": true, "parkingSpaces": true, "features": true,
	},
	"INDUSTRY": {
		"builtAreaSqm": true, "usableAreaSqm": true, "floor": true,
		"condition": true, "constructionYear": true, "parkingSpaces": true, "features": true,
	},
	"OPEN": {
		"features": true,
	},
	"PLB":       plotFields(),
	"PLD":       plotFields(),
	"PLC":       plotFields(),
	"PLL":       plotFields(),
	"PLH":       plotFields(),
	"AGR":       plotFields(),
	"PLR":       plotFields(),
	"PLM":       plotFields(),
	"PLOT_BASE": plotFields(),
}

func plotFields() map[string]bool {
	return map[string]bool{
		"grossPlotAreaSqm": true,
		"netPlotAreaSqm":   true,
		"plotWidthM":       true,
		"plotLengthM":      true,
		"features":         true,
	}
}

var variantAllowedFeatures = map[string]map[string]bool{
	"APT": {
		"FURNITURE": true, "SOLAR_HEATER": true, "PARENTS_SUITE": true,
		"AIR_CONDITIONING": true, "STORAGE_ROOM": true, "SAFE_ROOM": true,
		"ACCESSIBLE": true, "WINDOW_BARS": true, "BUILDING_COMMITTEE": true,
	},
	"LND": {
		"FURNITURE": true, "SOLAR_HEATER": true, "PARENTS_SUITE": true,
		"AIR_CONDITIONING": true, "STORAGE_ROOM": true, "SAFE_ROOM": true,
		"ACCESSIBLE": true, "WINDOW_BARS": true,
	},
	"RETAIL":   commercialFeatures(),
	"OFFICE":   commercialFeatures(),
	"INDUSTRY": commercialFeatures(),
	"OPEN":     commercialFeatures(),
	"PLB":      {"VALID_ZONING_PLAN": true},
	"PLC":      {"VALID_ZONING_PLAN": true},
	"PLL":      {"VALID_ZONING_PLAN": true},
	"PLH":      {"VALID_ZONING_PLAN": true},
	"PLOT_BASE": {"VALID_ZONING_PLAN": true},
	"PLD":      {"VALID_ZONING_PLAN": true, "MIXED_USES": true, "HOUSING_MIX": true},
	"AGR": {
		"VALID_ZONING_PLAN": true, "FENCEABLE": true, "WATER_CONNECTION": true,
		"ELECTRICITY_CONNECTION": true, "ADJACENT_CONSTRUCTION": true, "PLANNED_REZONING": true,
	},
	"PLR": {
		"VALID_ZONING_PLAN": true, "FENCEABLE": true, "WATER_CONNECTION": true,
		"ELECTRICITY_CONNECTION": true, "ADJACENT_CONSTRUCTION": true, "PLANNED_REZONING": true,
		"BALANCING_TABLES": true,
	},
	"PLM": {
		"VALID_ZONING_PLAN": true, "FENCEABLE": true, "WATER_CONNECTION": true,
		"ELECTRICITY_CONNECTION": true, "ADJACENT_CONSTRUCTION": true, "PLANNED_REZONING": true,
		"BALANCING_TABLES": true,
	},
}

func commercialFeatures() map[string]bool {
	return map[string]bool{
		"ACCESSIBLE": true, "AIR_CONDITIONING": true, "ELEVATOR": true,
		"INTERNET": true, "LOADING_ACCESS": true, "FENCED": true,
		"WATER_CONNECTION": true, "ELECTRICITY_CONNECTION": true,
	}
}

func buildManagedProperty(
	req domain.ScrapeRequest,
	prop domain.Property,
	images []string,
	askingPrice string,
) (map[string]any, *domain.PropertyDetailRecord, bool) {
	cls := classifyProperty(prop)
	listingType := inferListingType(prop.PropertyType, prop.ListingStatus, prop.SourceURL)
	commercialStatus := inferCommercialStatus(prop.ListingStatus, listingType)

	assignedTo := ""
	if req.AssignedToID != nil {
		assignedTo = strings.TrimSpace(*req.AssignedToID)
	}

	publicationStatus := "DRAFT"
	publicListing := false
	aiEnabled := false
	isActive := commercialStatus == "AVAILABLE"
	if commercialStatus == "SOLD" || commercialStatus == "RENTED" {
		publicationStatus = "ARCHIVED"
	} else if assignedTo != "" {
		// turnoya-lite requires assignedToId, publicListing, and aiEnabled to publish.
		publicationStatus = "PUBLISHED"
		publicListing = true
		aiEnabled = true
	}

	currency := prop.Currency
	if currency == "" {
		currency = "USD"
	}

	fields := buildDraftFields(prop, cls, listingType)
	extras := buildDraftExtras(prop, cls)
	photoDetails := buildPhotoDetails(prop.Name, images)

	draft := domain.PropertyDraft{
		Name:              prop.Name,
		PublicDescription: prop.Description,
		ListingType:       listingType,
		Category:          cls.category,
		Group:             cls.group,
		Type:              cls.typeName,
		OwnerContactID:    "",
		AssignedToID:      assignedTo,
		AgentsID:          []string{},
		AskingPrice:       askingPrice,
		Currency:          currency,
		IsActive:          isActive,
		CommercialStatus:  commercialStatus,
		PublicationStatus: publicationStatus,
		PublicListing:     publicListing,
		AIEnabled:         aiEnabled,
		Channels:          []string{},
		Fields:            fields,
		Extras:            extras,
		PhotoDetails:      photoDetails,
	}

	metadata := buildPublicMetadata(draft, cls)
	visible := isLegacyVisible(draft)
	detail := &domain.PropertyDetailRecord{
		CreationKey: buildCreationKey(prop.ExternalSource, prop.ExternalID),
		Data: domain.StoredProperty{
			Draft:   draft,
			History: []domain.PropertyDetailHistoryEntry{},
			Legacy:  map[string]any{},
		},
	}

	return metadata, detail, visible
}

func classifyProperty(prop domain.Property) propertyClassification {
	t := strings.ToLower(strings.TrimSpace(prop.PropertyType + " " + prop.GeneralFeatures["Property Subtype"]))
	s := strings.ToLower(strings.TrimSpace(prop.GeneralFeatures["Architectural Style"]))
	n := strings.ToLower(strings.TrimSpace(prop.Name))

	switch {
	case strings.Contains(t, "פנטהאוז"):
		return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_PENTHOUSE", "APARTAMENTO", "APT"}
	case strings.Contains(t, "דופלקס"):
		return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_DUPLEX", "APARTAMENTO", "APT"}
	case strings.Contains(t, "טריפלקס"):
		return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_TRIPLEX", "APARTAMENTO", "APT"}
	case strings.Contains(t, "דירת גן"):
		return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_GARDEN", "APARTAMENTO", "APT"}
	case strings.Contains(t, "דירה") || strings.Contains(t, "סטודיו"):
		return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_STANDARD", "APARTAMENTO", "APT"}
	case strings.Contains(t, "וילה"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_VILLA", "CASA", "LND"}
	case strings.Contains(t, "דו משפחתי"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_TWO_FAMILY", "CASA", "LND"}
	case strings.Contains(t, "קוטג"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_COTTAGE", "CASA", "LND"}
	case strings.Contains(t, "בית פרטי"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_UNIT", "CASA", "LND"}
	case strings.Contains(t, "משק") || strings.Contains(t, "נחלה"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_FARM", "FINCA", "LND"}
	case strings.Contains(t, "מגרש"):
		return propertyClassification{"PLOT", "PLOT", "PLOT_BUILDABLE", "TERRENO", "PLB"}
	case strings.Contains(t, "משרד"):
		return propertyClassification{"COMMERCIAL", "OFFICE", "OFFICE_OFFICES", "OFICINA", "OFFICE"}
	case strings.Contains(t, "מחסן") || strings.Contains(t, "תעשיה"):
		return propertyClassification{"COMMERCIAL", "INDUSTRY", "INDUSTRY_WAREHOUSE", "BODEGA", "INDUSTRY"}
	case strings.Contains(t, "חניה"):
		return propertyClassification{"COMMERCIAL", "RETAIL_SERVICES", "RETAIL_SERVICES_PARKING", "LOCAL", "OPEN"}
	case strings.Contains(t, "מסחרי") || strings.Contains(t, "חנות"):
		return propertyClassification{"COMMERCIAL", "RETAIL_SERVICES", "RETAIL_SERVICES_SHOP", "LOCAL", "RETAIL"}

	case strings.Contains(t, "condo") || strings.Contains(t, "apartment") || strings.Contains(t, "flat"):
		if strings.Contains(s, "penthouse") || strings.Contains(n, "penthouse") || strings.Contains(n, " ph") {
			return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_PENTHOUSE", "APARTAMENTO", "APT"}
		}
		if strings.Contains(s, "duplex") {
			return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_DUPLEX", "APARTAMENTO", "APT"}
		}
		if strings.Contains(s, "triplex") {
			return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_TRIPLEX", "APARTAMENTO", "APT"}
		}
		if strings.Contains(s, "garden") {
			return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_GARDEN", "APARTAMENTO", "APT"}
		}
		return propertyClassification{"RESIDENTIAL", "APARTMENT", "APARTMENT_STANDARD", "APARTAMENTO", "APT"}

	case strings.Contains(t, "villa"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_VILLA", "CASA", "LND"}

	case strings.Contains(t, "multi-family") || strings.Contains(t, "duplex") || strings.Contains(t, "townhouse"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_TWO_FAMILY", "CASA", "LND"}

	case strings.Contains(t, "cottage"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_COTTAGE", "CASA", "LND"}

	case strings.Contains(t, "farm") || strings.Contains(t, "ranch"):
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_FARM", "FINCA", "LND"}

	case strings.Contains(t, "land"):
		if strings.Contains(t, "commercial") || strings.Contains(t, "com land") {
			return propertyClassification{"PLOT", "BUSINESS_PLOT", "BUSINESS_PLOT_COMMERCE", "TERRENO", "PLC"}
		}
		if strings.Contains(t, "agricultural") {
			return propertyClassification{"PLOT", "AGRICULTURAL_PLOT", "AGRICULTURAL_PLOT_AGRICULTURAL", "TERRENO", "AGR"}
		}
		return propertyClassification{"PLOT", "PLOT", "PLOT_BUILDABLE", "TERRENO", "PLB"}

	case strings.Contains(t, "office"):
		return propertyClassification{"COMMERCIAL", "OFFICE", "OFFICE_OFFICES", "OFICINA", "OFFICE"}

	case strings.Contains(t, "warehouse") || strings.Contains(t, "industrial"):
		return propertyClassification{"COMMERCIAL", "INDUSTRY", "INDUSTRY_WAREHOUSE", "BODEGA", "INDUSTRY"}

	case strings.Contains(t, "parking") || strings.Contains(t, "boat dock"):
		return propertyClassification{"COMMERCIAL", "RETAIL_SERVICES", "RETAIL_SERVICES_PARKING", "LOCAL", "OPEN"}

	case strings.Contains(t, "commercial") || strings.Contains(t, "com lease") || strings.Contains(t, "business"):
		return propertyClassification{"COMMERCIAL", "RETAIL_SERVICES", "RETAIL_SERVICES_SHOP", "LOCAL", "RETAIL"}

	default:
		return propertyClassification{"RESIDENTIAL", "LANDED_HOUSE", "LANDED_HOUSE_UNIT", "CASA", "LND"}
	}
}

func inferListingType(rawType, status, sourceURL string) string {
	combined := strings.ToLower(rawType + " " + status + " " + sourceURL)
	if strings.Contains(combined, "משכיר") || strings.Contains(combined, "להשכרה") || strings.Contains(combined, "שכירות") {
		return "RENT"
	}
	if strings.Contains(combined, "מוכר") || strings.Contains(combined, "למכירה") {
		return "SALE"
	}
	if strings.Contains(combined, "rental") || strings.Contains(combined, "lease") || strings.Contains(combined, "for rent") {
		return "RENT"
	}
	return "SALE"
}

func inferCommercialStatus(status, listingType string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch {
	case strings.Contains(s, "sold") || strings.Contains(s, "closed"):
		if listingType == "RENT" {
			return "RENTED"
		}
		return "SOLD"
	case strings.Contains(s, "pending") || strings.Contains(s, "contingent"):
		return "RESERVED"
	default:
		return "AVAILABLE"
	}
}

func buildDraftFields(prop domain.Property, cls propertyClassification, listingType string) map[string]any {
	raw := make(map[string]any)
	populateLocationFields(raw, prop)
	populateDimensionAndBuildingFields(raw, prop)
	populatePlotFields(raw, prop)
	if listingType == "RENT" {
		populateRentalFields(raw, prop)
	}
	if features := extractAllowedFeatures(prop, cls.variant); len(features) > 0 {
		raw["features"] = features
	}

	// Enforce strict variant allowlist so turnoya-lite validateDraft never receives invalid keys.
	allowedForVariant := variantAllowedFields[cls.variant]
	filtered := make(map[string]any, len(raw))
	for k, v := range raw {
		if isEmptyValue(v) {
			continue
		}
		if universalFields[k] || allowedForVariant[k] {
			filtered[k] = v
		}
	}
	return filtered
}

func populateLocationFields(dst map[string]any, prop domain.Property) {
	country := extractCountryCode(prop)
	if country != "" {
		dst["location.countryCode"] = country
	}
	if prop.City != "" {
		dst["location.city"] = prop.City
	}
	if prop.Neighborhood != "" {
		dst["location.neighborhood"] = prop.Neighborhood
	}
	houseNum, street := extractStreetAndHouseNumber(prop.Name)
	if street != "" {
		dst["location.street"] = street
	}
	if houseNum != "" {
		dst["location.houseNumber"] = houseNum
	}
	if prop.Zip != "" {
		dst["location.postalCode"] = prop.Zip
	}

	hasExact := street != "" || houseNum != ""
	if lat, ok := parseNumber(prop.Latitude); ok && lat >= -90 && lat <= 90 {
		dst["location.latitude"] = lat
		hasExact = true
	}
	if lng, ok := parseNumber(prop.Longitude); ok && lng >= -180 && lng <= 180 {
		dst["location.longitude"] = lng
		hasExact = true
	}
	if hasExact {
		dst["location.publicPrecision"] = "EXACT"
	} else if prop.Neighborhood != "" {
		dst["location.publicPrecision"] = "NEIGHBORHOOD"
	} else {
		dst["location.publicPrecision"] = "APPROXIMATE"
	}
}

func populateDimensionAndBuildingFields(dst map[string]any, prop domain.Property) {
	if sqm, ok := parseFirstNumber(combinedMap(prop.Attributes, prop.GeneralFeatures), "Built Area Sqm", "Area Sqm"); ok && sqm > 0 {
		sqm = round2(sqm)
		dst["builtAreaSqm"] = sqm
		dst["usableAreaSqm"] = sqm
	} else if sqft, ok := parseAreaSqFt(prop); ok && sqft > 0 {
		sqm := round2(sqft * sqFtToSqM)
		dst["builtAreaSqm"] = sqm
		dst["usableAreaSqm"] = sqm
	}
	if usableSqm, ok := parseFirstNumber(prop.GeneralFeatures, "Usable Area Sqm"); ok && usableSqm > 0 {
		dst["usableAreaSqm"] = round2(usableSqm)
	} else if usableSqFt, ok := parseFirstNumber(prop.GeneralFeatures, "Usable Area", "Net Living Area"); ok && usableSqFt > 0 {
		dst["usableAreaSqm"] = round2(usableSqFt * sqFtToSqM)
	}
	if gardenSqm, ok := parseFirstNumber(prop.GeneralFeatures, "Garden Area Sqm"); ok && gardenSqm > 0 {
		dst["gardenAreaSqm"] = round2(gardenSqm)
	} else if gardenSqFt, ok := parseFirstNumber(prop.GeneralFeatures, "Garden Area", "Patio Area"); ok && gardenSqFt > 0 {
		dst["gardenAreaSqm"] = round2(gardenSqFt * sqFtToSqM)
	}
	if balconySqm, ok := parseFirstNumber(prop.GeneralFeatures, "Balcony Area Sqm"); ok && balconySqm > 0 {
		dst["balconyAreaSqm"] = round2(balconySqm)
	} else if balconySqFt, ok := parseFirstNumber(prop.GeneralFeatures, "Balcony Area", "Terrace Area"); ok && balconySqFt > 0 {
		dst["balconyAreaSqm"] = round2(balconySqFt * sqFtToSqM)
	}
	if basementSqFt, ok := parseFirstNumber(prop.GeneralFeatures, "Basement Area"); ok && basementSqFt > 0 {
		dst["basementAreaSqm"] = round2(basementSqFt * sqFtToSqM)
	}

	if rooms, ok := parseFirstNumber(combinedMap(prop.Attributes, prop.GeneralFeatures), "Total Rooms", "Rooms"); ok && rooms >= 0 {
		dst["rooms"] = rooms
	}
	if beds, ok := parseIntRange(prop.Bedrooms, 0, 200); ok {
		dst["bedrooms"] = beds
	}
	if baths, ok := parseIntFromSources(prop.FullBathrooms, prop.Attributes["Full Bathrooms"], prop.GeneralFeatures["Full Baths"]); ok && baths >= 0 {
		dst["bathrooms"] = baths
	}
	if toilets, ok := parseIntFromSources(prop.HalfBathrooms, prop.Attributes["Half Bathrooms"], prop.GeneralFeatures["Half Baths"]); ok && toilets >= 0 {
		dst["toilets"] = toilets
	}

	if year, ok := parseIntRange(prop.YearBuilt, 1, 9999); ok {
		dst["constructionYear"] = year
	}
	if cond := mapCondition(prop); cond != "" {
		dst["condition"] = cond
	}
	if garage, ok := parseFirstInt(prop.GeneralFeatures, 0, 500, "Garage Spaces", "Parking Spaces", "Covered Spaces"); ok {
		dst["parkingSpaces"] = garage
	}
	if levels, ok := parseFirstInt(prop.GeneralFeatures, 1, 200, "Stories Count", "Levels"); ok {
		dst["levels"] = levels
	}
	if floorNum, ok := parseFirstInt(prop.GeneralFeatures, -10, 300, "Unit Floor", "Floor", "Floor Number"); ok {
		dst["floor"] = floorNum
	}
	if bFloors, ok := parseFirstInt(prop.GeneralFeatures, 0, 300, "Building Floors", "Stories Total", "Total Floors"); ok {
		dst["floorsInBuilding"] = bFloors
	}
	if units, ok := parseFirstInt(prop.GeneralFeatures, 0, 10000, "Units in Building", "Total Units"); ok {
		dst["apartmentsInBuilding"] = units
	}
	if pos := mapUnitPosition(prop); pos != "" {
		dst["unitPosition"] = pos
	}
}

func populatePlotFields(dst map[string]any, prop domain.Property) {
	if lotSqFt, ok := parseLotSqFt(prop); ok && lotSqFt > 0 {
		sqm := round2(lotSqFt * sqFtToSqM)
		dst["netPlotAreaSqm"] = sqm
		dst["grossPlotAreaSqm"] = sqm
	} else if sqft, ok := parseAreaSqFt(prop); ok && sqft > 0 {
		sqm := round2(sqft * sqFtToSqM)
		dst["netPlotAreaSqm"] = sqm
		dst["grossPlotAreaSqm"] = sqm
	}
	if w, ok := parseFirstNumber(prop.GeneralFeatures, "Lot Width", "Frontage"); ok && w > 0 {
		dst["plotWidthM"] = round2(w * 0.3048)
	}
	if l, ok := parseFirstNumber(prop.GeneralFeatures, "Lot Depth", "Lot Length"); ok && l > 0 {
		dst["plotLengthM"] = round2(l * 0.3048)
	}
}

func populateRentalFields(dst map[string]any, prop domain.Property) {
	if rp := mapRentalPeriod(prop); rp != "" {
		dst["rentalPeriod"] = rp
	}
	if dep, ok := parseFirstNumber(prop.GeneralFeatures, "Security Deposit", "Deposit", "Deposit Amount"); ok && dep >= 0 {
		dst["deposit"] = dep
	}
	if fee, ok := parseFirstNumber(prop.GeneralFeatures, "Association Fee", "HOA Fee", "Maintenance Fee"); ok && fee >= 0 {
		dst["maintenanceFee"] = fee
	}
	if mp := mapMaintenancePeriod(prop); mp != "" {
		dst["maintenancePeriod"] = mp
	}
	if minTerm := firstNonEmpty(prop.GeneralFeatures["Minimum Lease"], prop.GeneralFeatures["Lease Term"]); minTerm != "" {
		dst["minimumRentalPeriod"] = minTerm
	}
	if avail := extractISODate(firstNonEmpty(prop.GeneralFeatures["Available Date"], prop.GeneralFeatures["Availability Date"])); avail != "" {
		dst["availableFrom"] = avail
	}
}

func extractAllowedFeatures(prop domain.Property, variant string) []string {
	allowed := variantAllowedFeatures[variant]
	if len(allowed) == 0 {
		return nil
	}

	corpus := strings.ToLower(strings.Join([]string{
		prop.Description,
		prop.GeneralFeatures["Cooling"],
		prop.GeneralFeatures["Appliances"],
		prop.GeneralFeatures["Security Features"],
		prop.GeneralFeatures["Community Features"],
		prop.GeneralFeatures["Interior Features"],
		prop.GeneralFeatures["Exterior Features"],
		prop.GeneralFeatures["Accessibility Features"],
		prop.GeneralFeatures["Furnished"],
		prop.GeneralFeatures["Water Source"],
		prop.GeneralFeatures["Electric"],
		prop.GeneralFeatures["Utilities"],
		prop.GeneralFeatures["Lot Features"],
		prop.GeneralFeatures["Zoning Description"],
	}, " | "))

	type rule struct {
		code     string
		keywords []string
	}
	rules := []rule{
		{code: "FURNITURE", keywords: []string{"furnished", "turnkey", "מרוהט"}},
		{code: "SOLAR_HEATER", keywords: []string{"solar", "דוד שמש"}},
		{code: "PARENTS_SUITE", keywords: []string{"primary suite", "master suite", "in-law"}},
		{code: "AIR_CONDITIONING", keywords: []string{"central air", "air conditioning", "a/c", "מיזוג", "מזגן"}},
		{code: "STORAGE_ROOM", keywords: []string{"storage", "walk-in closet", "מחסן"}},
		{code: "SAFE_ROOM", keywords: []string{"safe room", "panic room", "ממ״ד", "ממד"}},
		{code: "ACCESSIBLE", keywords: []string{"accessible", "wheelchair", "ada ", "elevator", "נגיש", "מעלית"}},
		{code: "WINDOW_BARS", keywords: []string{"window bars", "security bars", "סורגים"}},
		{code: "BUILDING_COMMITTEE", keywords: []string{"hoa", "association", "condo board", "ועד בית"}},
		{code: "ELEVATOR", keywords: []string{"elevator", "מעלית"}},
		{code: "INTERNET", keywords: []string{"internet", "fiber", "high speed"}},
		{code: "LOADING_ACCESS", keywords: []string{"loading dock", "truck"}},
		{code: "FENCED", keywords: []string{"fenced", "gated", "security gate"}},
		{code: "WATER_CONNECTION", keywords: []string{"public water", "city water", "waterfront"}},
		{code: "ELECTRICITY_CONNECTION", keywords: []string{"electric", "220v", "three phase"}},
		{code: "VALID_ZONING_PLAN", keywords: []string{"zoning"}},
	}

	var out []string
	for _, r := range rules {
		if !allowed[r.code] {
			continue
		}
		if containsAny(corpus, r.keywords) {
			out = append(out, r.code)
		}
	}
	return out
}

// buildDraftExtras populates Turnoya UI additionalFields (hogar-construccion) plus raw backup keys.
func buildDraftExtras(prop domain.Property, cls propertyClassification) map[string]any {
	extras := map[string]any{
		"sourceUrl":      prop.SourceURL,
		"externalId":     prop.ExternalID,
		"externalSource": prop.ExternalSource,
	}

	if style := mapUIStyle(prop.GeneralFeatures["Architectural Style"]); style != "" {
		extras["style"] = style
	}
	if lotSqFt, ok := parseLotSqFt(prop); ok && lotSqFt > 0 {
		extras["lotSize"] = fmt.Sprintf("%.2f m²", round2(lotSqFt*sqFtToSqM))
	}
	if sqft, ok := parseAreaSqFt(prop); ok && sqft > 0 {
		extras["privateArea"] = round2(sqft * sqFtToSqM)
	}
	if floors, ok := parseFirstInt(prop.GeneralFeatures, 1, 200, "Stories Count", "Levels"); ok {
		extras["floors"] = floors
	}

	corpus := strings.ToLower(strings.Join([]string{
		prop.Description,
		prop.GeneralFeatures["Patio/Porch Features"],
		prop.GeneralFeatures["Pool Features"],
		prop.GeneralFeatures["Security Features"],
		prop.GeneralFeatures["Community Features"],
		prop.GeneralFeatures["Interior Features"],
		prop.GeneralFeatures["Exterior Features"],
		prop.GeneralFeatures["Appliances"],
		prop.GeneralFeatures["Pets Allowed"],
		prop.GeneralFeatures["Furnished"],
		prop.GeneralFeatures["Listing Terms"],
		prop.GeneralFeatures["Property Subtype"],
	}, " | "))

	setBoolIfDetected := func(key string, found bool) {
		if found {
			extras[key] = true
		}
	}

	setBoolIfDetected("terraceBalcony", containsAny(corpus, []string{"terrace", "balcony", "patio", "porch", "lanai", "מרפסת"}))
	setBoolIfDetected("serviceRoom", containsAny(corpus, []string{"maid", "service room", "staff quarters", "cuarto de servicio"}))
	setBoolIfDetected("propertyStorage", containsAny(corpus, []string{"storage", "warehouse", "bodega", "מחסן"}))
	setBoolIfDetected("elevator", containsAny(corpus, []string{"elevator", "lift", "מעלית"}))
	setBoolIfDetected("isInComplex", cls.variant == "APT" || containsAny(corpus, []string{"gated", "community", "condominium", "townhouse", "complex"}))
	setBoolIfDetected("hasPool", containsAny(corpus, []string{"pool", "in ground", "בריכה"}))
	setBoolIfDetected("hasGarden", containsAny(corpus, []string{"garden", "yard", "lawn", "גינה"}))
	setBoolIfDetected("hasGym", containsAny(corpus, []string{"gym", "fitness"}))
	setBoolIfDetected("backupGenerator", containsAny(corpus, []string{"generator", "backup power"}))
	setBoolIfDetected("security24h", containsAny(corpus, []string{"security gate", "24h", "24-hour", "guard", "doorman"}))
	setBoolIfDetected("concierge", containsAny(corpus, []string{"concierge", "valet", "doorman"}))
	setBoolIfDetected("petFriendly", containsAny(corpus, []string{"pet friendly", "pets allowed", "pets ok"}))
	setBoolIfDetected("furnished", containsAny(corpus, []string{"furnished", "turnkey", "מרוהט"}))
	setBoolIfDetected("utilitiesIncluded", containsAny(corpus, []string{"utilities included", "water included"}))
	setBoolIfDetected("acceptsMortgage", containsAny(strings.ToLower(prop.GeneralFeatures["Listing Terms"]), []string{"conventional", "fha", "va", "financing", "mortgage"}))

	if adminFee, ok := parseFirstNumber(prop.GeneralFeatures, "Association Fee", "HOA Fee", "Maintenance Fee"); ok && adminFee > 0 {
		extras["adminFee"] = adminFee
	}
	if depositAmt, ok := parseFirstNumber(prop.GeneralFeatures, "Security Deposit", "Deposit", "Deposit Amount"); ok && depositAmt > 0 {
		extras["depositAmount"] = depositAmt
	}
	if tax, ok := parseCurrencyNumber(firstNonEmpty(prop.Taxes, prop.GeneralFeatures["Tax Annual Amount"])); ok && tax > 0 {
		extras["propertyTax"] = tax
	}

	if prop.VirtualTourURL != "" {
		extras["virtualTourUrl"] = prop.VirtualTourURL
	}
	if len(prop.Attributes) > 0 {
		extras["attributes"] = prop.Attributes
	}
	if len(prop.GeneralFeatures) > 0 {
		extras["generalFeatures"] = prop.GeneralFeatures
	}
	if len(prop.PriceHistory) > 0 {
		extras["priceHistory"] = prop.PriceHistory
	}
	return extras
}

func buildPhotoDetails(name string, images []string) map[string]string {
	details := make(map[string]string, len(images))
	label := strings.TrimSpace(name)
	if label == "" {
		label = "Property"
	}
	for i, imgURL := range images {
		details[imgURL] = fmt.Sprintf("%s - Photo %d", label, i+1)
	}
	return details
}

// buildPublicMetadata mirrors turnoya-lite's publicMetadata(draft) projection for Product.metadata.
func buildPublicMetadata(d domain.PropertyDraft, cls propertyClassification) map[string]any {
	m := map[string]any{
		"propertySchemaVersion": 1,
		"listingType":           d.ListingType,
		"category":              d.Category,
		"group":                 d.Group,
		"type":                  d.Type,
		"propertyType":          cls.legacyType,
		"commercialStatus":      d.CommercialStatus,
		"publicationStatus":     d.PublicationStatus,
	}

	for key, val := range d.Fields {
		if privateFieldKeys[key] || isEmptyValue(val) {
			continue
		}
		putNestedPath(m, key, val)
	}

	aliases := map[string]string{
		"location.city":         "city",
		"location.neighborhood": "neighborhood",
		"builtAreaSqm":          "builtArea",
		"constructionYear":      "yearBuilt",
		"parkingSpaces":         "parkingSpots",
		"condition":             "propertyCondition",
	}
	for srcKey, aliasKey := range aliases {
		if val, ok := d.Fields[srcKey]; ok && !isEmptyValue(val) {
			m[aliasKey] = val
		}
	}

	areaVal, hasArea := asFloat(d.Fields["builtAreaSqm"])
	if d.Category == "PLOT" {
		areaVal, hasArea = asFloat(d.Fields["netPlotAreaSqm"])
	} else if !hasArea {
		areaVal, hasArea = asFloat(d.Fields["usableAreaSqm"])
	}
	if hasArea {
		m["squareMeters"] = areaVal
		if areaVal > 0 && d.AskingPrice != "" {
			if price, err := strconv.ParseFloat(d.AskingPrice, 64); err == nil {
				m["pricePerSquareMeter"] = round2(price / areaVal)
			}
		}
	}

	if d.Fields["location.publicPrecision"] == "EXACT" {
		loc, _ := m["location"].(map[string]any)
		if loc == nil {
			loc = make(map[string]any)
		}
		for _, k := range []string{"street", "houseNumber", "postalCode", "latitude", "longitude"} {
			if val, ok := d.Fields["location."+k]; ok && !isEmptyValue(val) {
				loc[k] = val
			}
		}
		m["location"] = loc
	}

	return m
}

func isLegacyVisible(d domain.PropertyDraft) bool {
	return d.IsActive &&
		d.PublicationStatus == "PUBLISHED" &&
		d.CommercialStatus == "AVAILABLE" &&
		d.PublicListing &&
		d.AIEnabled &&
		len(d.Channels) == 0
}

func buildCreationKey(source, externalID string) string {
	sum := sha256.Sum256([]byte(source + ":" + externalID))
	return "scrappy-" + hex.EncodeToString(sum[:12])
}

func putNestedPath(target map[string]any, dottedKey string, value any) {
	parts := strings.Split(dottedKey, ".")
	curr := target
	for _, part := range parts[:len(parts)-1] {
		next, ok := curr[part].(map[string]any)
		if !ok {
			next = make(map[string]any)
			curr[part] = next
		}
		curr = next
	}
	curr[parts[len(parts)-1]] = value
}

func extractCountryCode(prop domain.Property) string {
	if c := strings.TrimSpace(prop.Attributes["Country"]); len(c) == 2 {
		return strings.ToUpper(c)
	}
	if c := strings.TrimSpace(prop.GeneralFeatures["Country"]); len(c) == 2 {
		return strings.ToUpper(c)
	}
	if strings.EqualFold(strings.TrimSpace(prop.Currency), "ILS") || hasHebrewText(prop.PropertyType+prop.ListingStatus) {
		return "IL"
	}
	return "US"
}

func hasHebrewText(s string) bool {
	for _, r := range s {
		if r >= 0x0590 && r <= 0x05FF {
			return true
		}
	}
	return false
}

func extractStreetAndHouseNumber(name string) (houseNum, street string) {
	firstPart := strings.TrimSpace(strings.Split(name, ",")[0])
	if firstPart == "" {
		return "", ""
	}
	if m := houseNumberStreetPattern.FindStringSubmatch(firstPart); len(m) == 3 {
		return m[1], strings.TrimSpace(m[2])
	}
	return "", firstPart
}

func mapCondition(prop domain.Property) string {
	raw := strings.ToLower(strings.Join([]string{
		prop.Attributes["Property Condition"],
		prop.GeneralFeatures["Property Condition"],
		prop.GeneralFeatures["Condition"],
		prop.GeneralFeatures["Development Status"],
		prop.GeneralFeatures["New Construction"],
		prop.GeneralFeatures["Year Built Details"],
	}, " "))
	switch {
	case strings.Contains(raw, "new construction") || strings.TrimSpace(strings.ToLower(prop.GeneralFeatures["New Construction"])) == "true" || strings.Contains(raw, "brand new"):
		return "NEW"
	case strings.Contains(raw, "renovat") || strings.Contains(raw, "remodel") || strings.Contains(raw, "updated"):
		return "RENOVATED"
	case strings.Contains(raw, "fair") || strings.Contains(raw, "good"):
		return "FAIR"
	case strings.Contains(raw, "fixer") || strings.Contains(raw, "old") || strings.Contains(raw, "as-is"):
		return "OLD"
	default:
		return ""
	}
}

func mapUnitPosition(prop domain.Property) string {
	raw := strings.ToLower(prop.GeneralFeatures["Architectural Style"] + " " + prop.GeneralFeatures["Property Subtype"] + " " + prop.PropertyType)
	switch {
	case strings.Contains(raw, "detached"):
		return "DETACHED"
	case strings.Contains(raw, "attached") || strings.Contains(raw, "townhouse") || strings.Contains(raw, "villa"):
		return "TERRACED"
	case strings.Contains(raw, "front"):
		return "FRONT"
	case strings.Contains(raw, "rear"):
		return "REAR"
	default:
		return ""
	}
}

func mapUIStyle(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	switch {
	case strings.Contains(s, "minimal"):
		return "MINIMALISTA"
	case strings.Contains(s, "industrial") || strings.Contains(s, "loft"):
		return "INDUSTRIAL"
	case strings.Contains(s, "rustic") || strings.Contains(s, "cottage") || strings.Contains(s, "cabin"):
		return "RUSTICO"
	case strings.Contains(s, "traditional") || strings.Contains(s, "colonial") || strings.Contains(s, "mediterranean") || strings.Contains(s, "victorian") || strings.Contains(s, "tudor") || strings.Contains(s, "cape cod"):
		return "CLASICO"
	case strings.Contains(s, "contemporary") || strings.Contains(s, "modern") || strings.Contains(s, "coastal"):
		return "MODERNO"
	default:
		return ""
	}
}

func mapRentalPeriod(prop domain.Property) string {
	raw := strings.ToLower(firstNonEmpty(prop.GeneralFeatures["Rental Period"], prop.GeneralFeatures["Lease Term"], prop.Attributes["Rental Period"]))
	switch {
	case strings.Contains(raw, "day") || strings.Contains(raw, "daily"):
		return "DAY"
	case strings.Contains(raw, "week") || strings.Contains(raw, "weekly"):
		return "WEEK"
	case strings.Contains(raw, "year") || strings.Contains(raw, "annual"):
		return "YEAR"
	default:
		return "MONTH"
	}
}

func mapMaintenancePeriod(prop domain.Property) string {
	raw := strings.ToLower(firstNonEmpty(prop.GeneralFeatures["Association Fee Frequency"], prop.GeneralFeatures["Maintenance Period"]))
	switch {
	case strings.Contains(raw, "year") || strings.Contains(raw, "annual"):
		return "YEAR"
	case strings.Contains(raw, "bimonth") || strings.Contains(raw, "bi-month"):
		return "BIMONTH"
	case raw != "":
		return "MONTH"
	default:
		return ""
	}
}

func parseAreaSqFt(prop domain.Property) (float64, bool) {
	if n, ok := parseNumber(prop.SqFt); ok && n > 0 {
		return n, true
	}
	return parseFirstNumber(combinedMap(prop.Attributes, prop.GeneralFeatures), "Living Area", "Building Area Total", "Sqr Footage")
}

func parseLotSqFt(prop domain.Property) (float64, bool) {
	return parseFirstNumber(combinedMap(prop.Attributes, prop.GeneralFeatures), "Lot Size Square Feet", "Lot Size", "Lot Area")
}

func parseFirstNumber(m map[string]string, keys ...string) (float64, bool) {
	for _, k := range keys {
		if val, ok := m[k]; ok {
			if n, ok := parseCurrencyNumber(val); ok {
				return n, true
			}
		}
	}
	return 0, false
}

func parseFirstInt(m map[string]string, min, max int, keys ...string) (int, bool) {
	for _, k := range keys {
		if val, ok := m[k]; ok {
			if n, ok := parseIntRange(val, min, max); ok {
				return n, true
			}
		}
	}
	return 0, false
}

func parseIntFromSources(values ...string) (int, bool) {
	for _, v := range values {
		if n, ok := parseIntRange(v, 0, 1000); ok {
			return n, true
		}
	}
	return 0, false
}

func parseCurrencyNumber(raw string) (float64, bool) {
	m := currencyNumPattern.FindString(strings.TrimSpace(raw))
	if m == "" {
		return 0, false
	}
	return parseNumber(m)
}

func extractISODate(raw string) string {
	return isoDatePattern.FindString(raw)
}

func combinedMap(a, b map[string]string) map[string]string {
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		if _, exists := out[k]; !exists {
			out[k] = v
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func containsAny(haystack string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(haystack, needle) {
			return true
		}
	}
	return false
}

func parseNumber(raw string) (float64, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if cleaned == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func parseIntRange(raw string, min, max int) (int, bool) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), ",", "")
	if cleaned == "" {
		return 0, false
	}
	n, err := strconv.Atoi(cleaned)
	if err != nil || n < min || n > max {
		return 0, false
	}
	return n, true
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return x == ""
	case []string:
		return len(x) == 0
	default:
		return false
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
