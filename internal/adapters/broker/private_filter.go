package broker

import "strings"

var allowedPrivatePortals = map[string]bool{
	"yad2":     true,
	"madlan":   true,
	"homeless": true,
	"facebook": true,
}

// IsPrivateOwnerListing enforces the permanent AIVY Discovery rule: private
// owners only, rejecting unknown portals and any agency/broker signal.
func IsPrivateOwnerListing(item map[string]any, requireExplicitProof bool) bool {
	if item == nil {
		return false
	}
	portal := strings.ToLower(asStr(item["portal"]))
	if !allowedPrivatePortals[portal] {
		return false
	}

	if asStr(item["agency"]) != "" {
		return false
	}
	if b, ok := asBool(item["merchant"]); ok && b {
		return false
	}
	if b, ok := asBool(item["hasAgent"]); ok && b {
		return false
	}
	if b, ok := asBool(item["isPrivateOwner"]); ok && !b {
		return false
	}
	if ct := strings.ToLower(asStr(item["contactType"])); ct != "" && ct != "private" {
		return false
	}
	if lb := strings.ToLower(asStr(item["listedBy"])); lb != "" && lb != "private" {
		return false
	}

	switch portal {
	case "yad2":
		_, hasOwner := item["isPrivateOwner"]
		_, hasMerchant := item["merchant"]
		if !hasOwner && !hasMerchant {
			return !requireExplicitProof
		}
		isPrivate, okOwner := asBool(item["isPrivateOwner"])
		merchant, okMerchant := asBool(item["merchant"])
		return okOwner && isPrivate && okMerchant && !merchant
	case "madlan":
		_, hasType := item["contactType"]
		_, hasAgent := item["hasAgent"]
		if !hasType && !hasAgent {
			return !requireExplicitProof
		}
		ct := strings.ToLower(asStr(item["contactType"]))
		agent, okAgent := asBool(item["hasAgent"])
		return ct == "private" && okAgent && !agent
	case "homeless":
		_, hasListed := item["listedBy"]
		_, hasAgency := item["agency"]
		if !hasListed && !hasAgency {
			return !requireExplicitProof
		}
		lb := strings.ToLower(asStr(item["listedBy"]))
		return lb == "private" && asStr(item["agency"]) == ""
	case "facebook":
		_, hasOwner := item["isPrivateOwner"]
		_, hasType := item["contactType"]
		_, hasListed := item["listedBy"]
		if !hasOwner && !hasType && !hasListed {
			return !requireExplicitProof
		}
		if isPrivate, ok := asBool(item["isPrivateOwner"]); ok && isPrivate {
			return true
		}
		if strings.ToLower(asStr(item["contactType"])) == "private" {
			return true
		}
		return strings.ToLower(asStr(item["listedBy"])) == "private"
	default:
		return false
	}
}

// FilterPrivateListings keeps only listings passing IsPrivateOwnerListing.
func FilterPrivateListings(items []map[string]any, requireExplicitProof bool) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if IsPrivateOwnerListing(item, requireExplicitProof) {
			out = append(out, item)
		}
	}
	return out
}
