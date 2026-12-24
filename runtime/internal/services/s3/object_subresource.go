package s3

import (
	"encoding/xml"
	"net/http"
)

func objectSubResource(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	if q, err := parseRawQueryKeys(rawQuery); err == nil {
		if _, ok := q["tagging"]; ok {
			return "tagging"
		}
	}
	return ""
}

func parseRawQueryKeys(raw string) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	for _, part := range splitQuery(raw) {
		if part == "" {
			continue
		}
		name, _, _ := splitQueryParam(part)
		out[name] = struct{}{}
	}
	return out, nil
}

func splitQuery(raw string) []string {
	return splitOnUnescaped(raw, '&')
}

func splitQueryParam(part string) (key, val string, ok bool) {
	key, val, found := splitOnFirst(part, '=')
	return key, val, found
}

func splitOnFirst(s string, sep byte) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func splitOnUnescaped(s string, sep byte) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != sep {
			continue
		}
		parts = append(parts, s[start:i])
		start = i + 1
	}
	parts = append(parts, s[start:])
	return parts
}

func isGetObjectTaggingRequest(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	return objectSubResource(r.URL.RawQuery) == "tagging"
}

func (h *Handler) getObjectTagging(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}
	if _, err := h.Store.HeadObject(r.Context(), bucket, key); err != nil {
		writeObjectError(w, h, bucket, key, err)
		return
	}
	type tag struct {
		Key   string `xml:"Key"`
		Value string `xml:"Value"`
	}
	type tagSet struct {
		Tag []tag `xml:"Tag"`
	}
	type tagging struct {
		XMLName xml.Name `xml:"Tagging"`
		Xmlns   string   `xml:"xmlns,attr"`
		TagSet  tagSet   `xml:"TagSet"`
	}
	writeXML(w, http.StatusOK, tagging{Xmlns: xmlNamespace})
}