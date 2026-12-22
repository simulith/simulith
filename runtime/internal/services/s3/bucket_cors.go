package s3

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const maxCORSRules = 100

var allowedCORSMethods = map[string]struct{}{
	"GET": {}, "PUT": {}, "POST": {}, "DELETE": {}, "HEAD": {},
}

type corsRuleXML struct {
	ID            string   `xml:"ID,omitempty"`
	AllowedOrigin []string `xml:"AllowedOrigin,omitempty"`
	AllowedMethod []string `xml:"AllowedMethod"`
	AllowedHeader []string `xml:"AllowedHeader,omitempty"`
	ExposeHeader  []string `xml:"ExposeHeader,omitempty"`
	MaxAgeSeconds *int     `xml:"MaxAgeSeconds,omitempty"`
}

type corsConfigurationXML struct {
	XMLName xml.Name      `xml:"CORSConfiguration"`
	Xmlns   string        `xml:"xmlns,attr,omitempty"`
	Rules   []corsRuleXML `xml:"CORSRule"`
}

func (h *Handler) getBucketCors(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	rules, err := h.Store.GetBucketCORS(r.Context(), bucket)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3CORSNotFound):
			writeError(w, http.StatusNotFound, "NoSuchCORSConfiguration", "The CORS configuration does not exist")
		default:
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket cors")
		}
		return
	}
	writeXML(w, http.StatusOK, corsConfigurationXML{Xmlns: xmlNamespace, Rules: corsRulesToXML(rules)})
}

func (h *Handler) putBucketCors(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to read request body")
		return
	}
	rules, code, msg := parseCORSConfiguration(body)
	if code != "" {
		status := http.StatusBadRequest
		writeError(w, status, code, msg)
		return
	}
	if err := h.Store.PutBucketCORS(r.Context(), bucket, rules); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket cors")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) deleteBucketCors(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	if err := h.Store.DeleteBucketCORS(r.Context(), bucket); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete bucket cors")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseCORSConfiguration(body []byte) ([]state.S3CORSRule, string, string) {
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema."
	}
	var doc corsConfigurationXML
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema."
	}
	if len(doc.Rules) == 0 {
		return nil, "InvalidRequest", "The CORS configuration must contain at least one CORSRule."
	}
	if len(doc.Rules) > maxCORSRules {
		return nil, "InvalidRequest", "The CORS configuration contains too many rules."
	}
	rules := make([]state.S3CORSRule, 0, len(doc.Rules))
	for _, rule := range doc.Rules {
		origins := trimNonEmpty(rule.AllowedOrigin)
		methods := normalizeCORSMethods(rule.AllowedMethod)
		if len(origins) == 0 || len(methods) == 0 {
			return nil, "InvalidRequest", "Each CORSRule requires AllowedOrigin and AllowedMethod."
		}
		for _, method := range methods {
			if _, ok := allowedCORSMethods[method]; !ok {
				return nil, "InvalidRequest", "AllowedMethod must be GET, PUT, POST, DELETE, or HEAD."
			}
		}
		rules = append(rules, state.S3CORSRule{
			ID:             strings.TrimSpace(rule.ID),
			AllowedOrigins: origins,
			AllowedMethods: methods,
			AllowedHeaders: trimNonEmpty(rule.AllowedHeader),
			ExposeHeaders:  trimNonEmpty(rule.ExposeHeader),
			MaxAgeSeconds:  rule.MaxAgeSeconds,
		})
	}
	return rules, "", ""
}

func corsRulesToXML(rules []state.S3CORSRule) []corsRuleXML {
	out := make([]corsRuleXML, 0, len(rules))
	for _, rule := range rules {
		out = append(out, corsRuleXML{
			ID:            rule.ID,
			AllowedOrigin: rule.AllowedOrigins,
			AllowedMethod: rule.AllowedMethods,
			AllowedHeader: rule.AllowedHeaders,
			ExposeHeader:  rule.ExposeHeaders,
			MaxAgeSeconds: rule.MaxAgeSeconds,
		})
	}
	return out
}

func trimNonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func normalizeCORSMethods(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		method := strings.ToUpper(strings.TrimSpace(value))
		if method != "" {
			out = append(out, method)
		}
	}
	return out
}
