package parser

import (
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

const sourceDomain = "myrealtyrealestate.com"

var (
	bgURLPattern   = regexp.MustCompile(`url\(['"]?([^'")]+)['"]?\)`)
	mlsURLPattern  = regexp.MustCompile(`/property/(?:\d+-)?([A-Za-z0-9]+)-`)
	digitsPattern  = regexp.MustCompile(`\d+`)
)

// MyRealtyParser parses listing search pages and property detail pages for myrealtyrealestate.com.
type MyRealtyParser struct{}

// NewMyRealtyParser returns a SiteParser for myrealtyrealestate.com.
func NewMyRealtyParser() *MyRealtyParser {
	return &MyRealtyParser{}
}

// SourceName returns the canonical externalSource identifier.
func (p *MyRealtyParser) SourceName() string {
	return sourceDomain
}

// NormalizeListingURL switches client-rendered rtype=map URLs to server-rendered rtype=list.
func (p *MyRealtyParser) NormalizeListingURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if !strings.Contains(strings.ToLower(parsed.Host), sourceDomain) {
		return rawURL
	}
	q := parsed.Query()
	rtype := strings.ToLower(q.Get("rtype"))
	if rtype == "map" || rtype == "" {
		q.Set("rtype", "list")
		parsed.RawQuery = q.Encode()
		return parsed.String()
	}
	return rawURL
}

// ParseListing extracts property card summaries and next-page URL from a search listing HTML page.
func (p *MyRealtyParser) ParseListing(r io.Reader, baseURL string) (domain.ListingPage, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return domain.ListingPage{}, fmt.Errorf("parse listing html: %w", err)
	}

	page := domain.ListingPage{
		TotalResults: parseIntDigits(doc.Find(".results-count").First().Text()),
	}

	seen := make(map[string]struct{})
	addItem := func(item domain.ListingItem) {
		if item.DetailURL == "" {
			return
		}
		if _, exists := seen[item.DetailURL]; exists {
			return
		}
		seen[item.DetailURL] = struct{}{}
		page.Items = append(page.Items, item)
	}

	// Map view cards (#map-listings-container .card)
	doc.Find("#map-listings-container .card").Each(func(_ int, card *goquery.Selection) {
		detailHref, _ := card.Find("a#mapListingDetailsLink").Attr("href")
		detailURL := resolveURL(baseURL, strings.TrimSpace(detailHref))
		if detailURL == "" {
			return
		}

		extID := extractCardExternalID(card, detailURL)
		city := normalizeSpace(card.Find(".card-body .card-title .card-city").First().Text())
		priceRaw := normalizeSpace(card.Find(".card-body .card-title .card-price").First().Text())
		title := normalizeSpace(card.Find(".card-footer.mobile-address .card-city").First().Text())
		if title == "" {
			title = city
		}

		thumbStyle, _ := card.Find(".card-img-top").Attr("style")
		thumbURL := extractBackgroundURL(thumbStyle)

		propType, sqft, beds, baths := extractCardMetrics(card)

		addItem(domain.ListingItem{
			ExternalID: extID,
			DetailURL:  detailURL,
			Title:      title,
			City:       city,
			PriceRaw:   priceRaw,
			Type:       propType,
			SqFt:       sqft,
			Beds:       beds,
			Baths:      baths,
			ThumbURL:   thumbURL,
		})
	})

	// SSR list view rows (.listing-row)
	doc.Find(".listing-row").Each(func(_ int, row *goquery.Selection) {
		detailHref, _ := row.Find(`a[href*="/property/"]`).First().Attr("href")
		detailURL := resolveURL(baseURL, strings.TrimSpace(detailHref))
		if detailURL == "" {
			return
		}
		extID, _ := row.Find("[data-mlsid]").First().Attr("data-mlsid")
		extID = strings.TrimSpace(extID)
		if extID == "" {
			extID = extractMLSFromURL(detailURL)
		}
		city := normalizeSpace(row.Find(".listing-row-content h3 a").First().Text())
		priceRaw := normalizeSpace(row.Find(".listing-row-content h4").First().Text())
		thumbStyle, _ := row.Find(".listing-row-image").First().Attr("style")
		addItem(domain.ListingItem{
			ExternalID: extID,
			DetailURL:  detailURL,
			Title:      city,
			City:       city,
			PriceRaw:   priceRaw,
			ThumbURL:   extractBackgroundURL(thumbStyle),
		})
	})

	// SSR grid view boxes (.listing-box)
	doc.Find(".listing-box").Each(func(_ int, box *goquery.Selection) {
		detailHref, _ := box.Attr("data-link")
		if strings.TrimSpace(detailHref) == "" {
			detailHref, _ = box.Find(`a[href*="/property/"]`).First().Attr("href")
		}
		detailURL := resolveURL(baseURL, strings.TrimSpace(detailHref))
		if detailURL == "" {
			return
		}
		extID, _ := box.Find("[data-mlsid]").First().Attr("data-mlsid")
		extID = strings.TrimSpace(extID)
		if extID == "" {
			extID = extractMLSFromURL(detailURL)
		}
		thumbURL, _ := box.Find(".listing-box-image").First().Attr("data-src")
		if strings.TrimSpace(thumbURL) == "" {
			thumbStyle, _ := box.Find(".listing-box-image").First().Attr("style")
			thumbURL = extractBackgroundURL(thumbStyle)
		}
		city := normalizeSpace(box.Find(".listing-box-title, .card-city").First().Text())
		priceRaw := normalizeSpace(box.Find(".listing-box-price, .card-price").First().Text())
		addItem(domain.ListingItem{
			ExternalID: extID,
			DetailURL:  detailURL,
			Title:      city,
			City:       city,
			PriceRaw:   priceRaw,
			ThumbURL:   strings.TrimSpace(thumbURL),
		})
	})

	page.TotalPages = extractTotalPages(doc)
	page.NextPageURL = extractNextPageURL(doc, baseURL)
	return page, nil
}

// PageURL builds a listing URL targeting a specific 1-based page number.
func (p *MyRealtyParser) PageURL(rawURL string, pageNum int) string {
	if pageNum <= 1 {
		return rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	q := parsed.Query()
	q.Set("page", strconv.Itoa(pageNum))
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// ParseProperty extracts full property attributes, features, price history, and image URLs.
func (p *MyRealtyParser) ParseProperty(r io.Reader, sourceURL string) (domain.Property, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return domain.Property{}, fmt.Errorf("parse property html: %w", err)
	}

	prop := domain.Property{
		ExternalSource:  sourceDomain,
		SourceURL:       sourceURL,
		Currency:        "USD",
		Attributes:      make(map[string]string),
		GeneralFeatures: make(map[string]string),
	}

	if canonical, ok := doc.Find(`meta[property="og:url"]`).Attr("content"); ok && strings.TrimSpace(canonical) != "" {
		prop.SourceURL = strings.TrimSpace(canonical)
	}
	if ogTitle, ok := doc.Find(`meta[property="og:title"]`).Attr("content"); ok {
		prop.Name = normalizeSpace(ogTitle)
	}
	if lat, ok := doc.Find(`meta[property="place:location:latitude"]`).Attr("content"); ok {
		prop.Latitude = strings.TrimSpace(lat)
	}
	if lng, ok := doc.Find(`meta[property="place:location:longitude"]`).Attr("content"); ok {
		prop.Longitude = strings.TrimSpace(lng)
	}

	parseOverviewSections(doc, &prop)
	parsePriceHistory(doc, &prop)
	parseGeneralFeatures(doc, &prop)
	parseGalleryImages(doc, &prop)

	if prop.PriceCents == 0 {
		doc.Find(".listing-detail-attribute").Each(func(_ int, sel *goquery.Selection) {
			if strings.EqualFold(normalizeSpace(sel.Find(".key").Text()), "Price") {
				if cents, ok := ParsePriceToCents(sel.Find(".value").Text()); ok {
					prop.PriceCents = cents
				}
			}
		})
	}

	if prop.ExternalID == "" {
		prop.ExternalID = extractMLSFromURL(prop.SourceURL)
	}
	if prop.Name == "" {
		prop.Name = prop.ExternalID
	}

	return prop, nil
}

func parseOverviewSections(doc *goquery.Document, prop *domain.Property) {
	doc.Find("div.overview").Each(func(_ int, section *goquery.Selection) {
		heading := normalizeSpace(section.Find("h5.key").First().Text())
		switch heading {
		case "Property Attributes":
			section.Find("ul li").Each(func(_ int, li *goquery.Selection) {
				key := strings.TrimSuffix(normalizeSpace(li.Find("strong").First().Text()), ":")
				val := normalizeSpace(li.Find("span").First().Text())
				if key == "" || val == "" {
					return
				}
				prop.Attributes[key] = val
				assignCoreAttribute(prop, key, val)
			})
		case "Property Description":
			desc := normalizeSpace(section.Find("p").First().Text())
			if desc != "" {
				prop.Description = desc
			}
		}
	})
}

func assignCoreAttribute(prop *domain.Property, key, val string) {
	switch key {
	case "MLS#":
		prop.ExternalID = val
	case "Type":
		prop.PropertyType = val
	case "Listing Status":
		prop.ListingStatus = val
	case "County":
		prop.County = val
	case "City":
		prop.City = val
	case "Area":
		prop.Area = val
	case "Neighborhood":
		prop.Neighborhood = val
	case "Zip":
		prop.Zip = val
	case "Year Built":
		prop.YearBuilt = val
	case "Taxes":
		prop.Taxes = val
	case "Price":
		if cents, ok := ParsePriceToCents(val); ok {
			prop.PriceCents = cents
		}
	case "Bedrooms":
		prop.Bedrooms = val
	case "Full Bathrooms":
		prop.FullBathrooms = val
	case "Half Bathrooms":
		prop.HalfBathrooms = val
	case "Sqr Footage":
		prop.SqFt = val
	}
}

func parsePriceHistory(doc *goquery.Document, prop *domain.Property) {
	doc.Find("#price_history_list tbody tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		date := normalizeSpace(tds.Eq(0).Text())
		event := normalizeSpace(tds.Eq(1).Text())
		if date == "" && event == "" {
			return
		}
		prop.PriceHistory = append(prop.PriceHistory, domain.PriceHistoryEntry{
			Date:  date,
			Event: event,
		})
	})
}

func parseGeneralFeatures(doc *goquery.Document, prop *domain.Property) {
	doc.Find("#general-features tbody tr").Each(func(_ int, tr *goquery.Selection) {
		key := normalizeSpace(tr.Find("th").First().Text())
		val := normalizeSpace(tr.Find("td").First().Text())
		if key == "" {
			return
		}
		prop.GeneralFeatures[key] = val
		if strings.EqualFold(key, "Virtual Tour") && val != "" {
			prop.VirtualTourURL = val
		}
	})
}

func parseGalleryImages(doc *goquery.Document, prop *domain.Property) {
	seen := make(map[string]struct{})
	addImage := func(raw string) {
		u := strings.TrimSpace(raw)
		if u == "" || (!strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://")) {
			return
		}
		if _, exists := seen[u]; exists {
			return
		}
		seen[u] = struct{}{}
		prop.ImageURLs = append(prop.ImageURLs, u)
	}

	// Primary carousel contains full-size WebP proxy URLs.
	doc.Find(".gallery .roomvo-container").Each(func(_ int, el *goquery.Selection) {
		if u, ok := el.Attr("data-image-url"); ok {
			addImage(u)
		}
	})
	doc.Find(".gallery .gallery-item").Each(func(_ int, el *goquery.Selection) {
		if u, ok := el.Attr("data-mfp-src"); ok {
			addImage(u)
		}
		if u, ok := el.Attr("data-src"); ok {
			addImage(u)
		}
	})
	// Thumbnail strip links mirror the primary gallery when carousel containers are absent.
	if len(prop.ImageURLs) == 0 {
		doc.Find("a.pic-link").Each(func(_ int, el *goquery.Selection) {
			if u, ok := el.Attr("href"); ok {
				addImage(u)
			}
		})
	}
	if len(prop.ImageURLs) == 0 {
		if ogImg, ok := doc.Find(`meta[property="og:image"]`).Attr("content"); ok {
			addImage(ogImg)
		}
	}
}

func extractCardExternalID(card *goquery.Selection, detailURL string) string {
	if mlsID, ok := card.Find(".saveListing").Attr("data-mlsid"); ok && strings.TrimSpace(mlsID) != "" {
		return strings.TrimSpace(mlsID)
	}
	if rawID, ok := card.Find(".card-actions").Attr("id"); ok && strings.TrimSpace(rawID) != "" {
		parts := strings.SplitN(strings.TrimSpace(rawID), "_", 2)
		if len(parts) == 2 && parts[1] != "" {
			return parts[1]
		}
		return strings.TrimSpace(rawID)
	}
	return extractMLSFromURL(detailURL)
}

func extractCardMetrics(card *goquery.Selection) (propType, sqft, beds, baths string) {
	card.Find(".card-footer .size-data").Each(func(_ int, row *goquery.Selection) {
		row.Find(".card-label").Each(func(i int, lbl *goquery.Selection) {
			label := strings.ToLower(normalizeSpace(lbl.Text()))
			valSel := row.Find(".card-value").Eq(i)
			val := normalizeSpace(valSel.Text())
			switch label {
			case "type":
				propType = val
			case "size":
				sqft = normalizeSpace(valSel.Find("span").First().Text())
				if sqft == "" {
					sqft = val
				}
			case "rooms":
				spans := valSel.Find("span")
				if spans.Length() >= 2 {
					beds = normalizeSpace(spans.Eq(0).Text())
					baths = normalizeSpace(spans.Eq(1).Text())
				}
			}
		})
	})
	return propType, sqft, beds, baths
}

func extractTotalPages(doc *goquery.Document) int {
	if lastAttr, ok := doc.Find(".paginationjs-last").First().Attr("data-num"); ok {
		if n := parseIntDigits(lastAttr); n > 0 {
			return n
		}
	}
	maxPage := 0
	doc.Find("ul.pagination li.numpage a.page-link").Each(func(_ int, a *goquery.Selection) {
		if n := parseIntDigits(a.Text()); n > maxPage {
			maxPage = n
		}
	})
	return maxPage
}

func extractNextPageURL(doc *goquery.Document, baseURL string) string {
	// SSR list/grid pagination uses Bootstrap ul.pagination with li.page-item.active.
	nextLi := doc.Find("ul.pagination li.page-item.active").First().Next()
	if nextLi.Length() > 0 && !nextLi.HasClass("disabled") {
		if nextHref, ok := nextLi.Find("a.page-link").Attr("href"); ok {
			if trimmed := strings.TrimSpace(nextHref); trimmed != "" {
				return resolveURL(baseURL, trimmed)
			}
		}
	}

	next := doc.Find(".paginationjs-next").First()
	if next.Length() == 0 || next.HasClass("disabled") {
		return ""
	}
	if href, ok := next.Find("a").Attr("href"); ok && strings.TrimSpace(href) != "" {
		return resolveURL(baseURL, strings.TrimSpace(href))
	}
	numStr, ok := next.Attr("data-num")
	if !ok || strings.TrimSpace(numStr) == "" || baseURL == "" {
		return ""
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	q := parsed.Query()
	q.Set("page", strings.TrimSpace(numStr))
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// ParsePriceToCents parses currency text like "$ 50,000,000" or "$450,500.75" into cents.
func ParsePriceToCents(raw string) (int64, bool) {
	cleaned := strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || r == '.' {
			return r
		}
		return -1
	}, raw)
	if cleaned == "" {
		return 0, false
	}

	parts := strings.Split(cleaned, ".")
	if len(parts) > 2 {
		return 0, false
	}
	wholePart := parts[0]
	if wholePart == "" {
		wholePart = "0"
	}
	dollars, err := strconv.ParseInt(wholePart, 10, 64)
	if err != nil {
		return 0, false
	}

	var cents int64
	if len(parts) == 2 && parts[1] != "" {
		frac := parts[1]
		if len(frac) == 1 {
			frac += "0"
		} else if len(frac) > 2 {
			frac = frac[:2]
		}
		c, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, false
		}
		cents = c
	}

	return dollars*100 + cents, true
}

func extractMLSFromURL(rawURL string) string {
	matches := mlsURLPattern.FindStringSubmatch(rawURL)
	if len(matches) == 2 {
		return matches[1]
	}
	return ""
}

func extractBackgroundURL(style string) string {
	matches := bgURLPattern.FindStringSubmatch(style)
	if len(matches) == 2 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

func resolveURL(baseURL, ref string) string {
	if ref == "" {
		return ""
	}
	parsedRef, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if parsedRef.IsAbs() {
		return parsedRef.String()
	}
	if baseURL == "" {
		return parsedRef.String()
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil {
		return ref
	}
	return parsedBase.ResolveReference(parsedRef).String()
}

func parseIntDigits(raw string) int {
	joined := strings.Join(digitsPattern.FindAllString(raw, -1), "")
	if joined == "" {
		return 0
	}
	n, err := strconv.Atoi(joined)
	if err != nil {
		return 0
	}
	return n
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
