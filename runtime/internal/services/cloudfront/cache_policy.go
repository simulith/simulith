package cloudfront

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	cfCachePolicyPrefix    = cfAPIPrefix + "/cache-policy"
	managedCachePolicyType = "managed"
)

type managedCachePolicy struct {
	ID         string
	Name       string
	Comment    string
	MinTTL     int64
	DefaultTTL int64
	MaxTTL     int64
	Gzip       bool
	Brotli     bool
}

// AWS managed cache policy IDs are public constants (not account-scoped).
var managedCachePolicies = []managedCachePolicy{
	{
		ID:         "658327ea-f89d-4fab-a63d-7e88639e58f6",
		Name:       "Managed-CachingOptimized",
		Comment:    "Optimize cache efficiency",
		MinTTL:     1,
		DefaultTTL: 86400,
		MaxTTL:     31536000,
		Gzip:       true,
		Brotli:     true,
	},
	{
		ID:         "4135ea2d-6df8-44a3-9df3-4b5a84be39ad",
		Name:       "Managed-CachingDisabled",
		Comment:    "Disable caching",
		MinTTL:     0,
		DefaultTTL: 0,
		MaxTTL:     0,
		Gzip:       false,
		Brotli:     false,
	},
	{
		ID:         "b2884449-e4de-46a7-ac36-70bc7f1ddd6d",
		Name:       "Managed-CachingOptimizedForUncompressedObjects",
		Comment:    "Optimize cache efficiency for uncompressed objects",
		MinTTL:     1,
		DefaultTTL: 86400,
		MaxTTL:     31536000,
		Gzip:       false,
		Brotli:     false,
	},
}

func lookupManagedCachePolicy(id string) *managedCachePolicy {
	for i := range managedCachePolicies {
		if managedCachePolicies[i].ID == id {
			return &managedCachePolicies[i]
		}
	}
	return nil
}

func isCachePolicyListRequest(path string, method string) bool {
	return path == cfCachePolicyPrefix && method == http.MethodGet
}

func isCachePolicyGetRequest(path string, method string) bool {
	return strings.HasPrefix(path, cfCachePolicyPrefix+"/") && method == http.MethodGet
}

func (h *Handler) serveListCachePolicies(w http.ResponseWriter, _ *http.Request) {
	writeRESTXML(w, buildListCachePoliciesResponse())
}

func (h *Handler) serveGetCachePolicy(w http.ResponseWriter, _ *http.Request, id string) {
	policy := lookupManagedCachePolicy(id)
	if policy == nil {
		writeRESTError(w, http.StatusNotFound, "NoSuchCachePolicy", "The specified cache policy does not exist.")
		return
	}
	w.Header().Set("ETag", cachePolicyETag(policy.ID))
	writeRESTXML(w, buildGetCachePolicyResponse(policy))
}

func cachePolicyETag(id string) string {
	return "E" + strings.ReplaceAll(id, "-", "")[:12]
}

func cachePolicyLastModified() string {
	return time.Date(2020, 9, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

func buildListCachePoliciesResponse() []byte {
	var b strings.Builder
	b.WriteString(`<CachePolicyList xmlns="`)
	b.WriteString(cfXMLNS)
	b.WriteString(`"><MaxItems>`)
	b.WriteString(fmt.Sprint(len(managedCachePolicies)))
	b.WriteString(`</MaxItems><Quantity>`)
	b.WriteString(fmt.Sprint(len(managedCachePolicies)))
	b.WriteString(`</Quantity><Items>`)
	for i := range managedCachePolicies {
		writeCachePolicySummaryXML(&b, &managedCachePolicies[i])
	}
	b.WriteString(`</Items></CachePolicyList>`)
	return []byte(b.String())
}

func buildGetCachePolicyResponse(policy *managedCachePolicy) []byte {
	var b strings.Builder
	writeCachePolicyXML(&b, policy, true)
	return []byte(b.String())
}

func writeCachePolicySummaryXML(b *strings.Builder, policy *managedCachePolicy) {
	b.WriteString(`<CachePolicySummary><Type>`)
	b.WriteString(managedCachePolicyType)
	b.WriteString(`</Type>`)
	writeCachePolicyXML(b, policy, false)
	b.WriteString(`</CachePolicySummary>`)
}

func writeCachePolicyXML(b *strings.Builder, policy *managedCachePolicy, xmlns bool) {
	b.WriteString(`<CachePolicy`)
	if xmlns {
		b.WriteString(` xmlns="`)
		b.WriteString(cfXMLNS)
		b.WriteString(`"`)
	}
	b.WriteString(`>`)
	writeElem(b, "Id", policy.ID)
	writeElem(b, "LastModifiedTime", cachePolicyLastModified())
	b.WriteString(`<CachePolicyConfig>`)
	writeElem(b, "Comment", policy.Comment)
	writeElem(b, "Name", policy.Name)
	writeElem(b, "DefaultTTL", fmt.Sprint(policy.DefaultTTL))
	writeElem(b, "MaxTTL", fmt.Sprint(policy.MaxTTL))
	writeElem(b, "MinTTL", fmt.Sprint(policy.MinTTL))
	b.WriteString(`<ParametersInCacheKeyAndForwardedToOrigin>`)
	writeElem(b, "EnableAcceptEncodingGzip", boolXML(policy.Gzip))
	writeElem(b, "EnableAcceptEncodingBrotli", boolXML(policy.Brotli))
	b.WriteString(`<CookiesConfig><CookieBehavior>none</CookieBehavior></CookiesConfig>`)
	b.WriteString(`<HeadersConfig><HeaderBehavior>none</HeaderBehavior></HeadersConfig>`)
	b.WriteString(`<QueryStringsConfig><QueryStringBehavior>none</QueryStringBehavior></QueryStringsConfig>`)
	b.WriteString(`</ParametersInCacheKeyAndForwardedToOrigin></CachePolicyConfig></CachePolicy>`)
}

func boolXML(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
