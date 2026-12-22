package s3

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type s3NotificationFilterRule struct {
	Name  string `xml:"Name"`
	Value string `xml:"Value"`
}

type s3NotificationS3KeyFilter struct {
	Rules []s3NotificationFilterRule `xml:"FilterRule"`
}

type s3NotificationFilter struct {
	S3Key s3NotificationS3KeyFilter `xml:"S3Key"`
}

func (h *Handler) putBucketNotificationConfiguration(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.Logger.Error("s3 PutBucketNotificationConfiguration read body failed", "bucket", bucket, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to read request body")
		return
	}

	cfg, err := parseNotificationConfigurationBody(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
		return
	}

	if err := h.Store.PutBucketNotificationConfiguration(r.Context(), bucket, cfg); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		h.Logger.Error("s3 PutBucketNotificationConfiguration failed", "bucket", bucket, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket notification configuration")
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) getBucketNotificationConfiguration(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	cfg, err := h.Store.GetBucketNotificationConfiguration(r.Context(), bucket)
	if err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		h.Logger.Error("s3 GetBucketNotificationConfiguration failed", "bucket", bucket, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket notification configuration")
		return
	}

	writeXML(w, http.StatusOK, notificationConfigurationToXML(cfg))
}

func parseNotificationConfigurationBody(body []byte) (state.S3NotificationConfiguration, error) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return state.S3NotificationConfiguration{}, nil
	}
	if body[0] == '{' {
		return parseNotificationConfigurationJSON(body)
	}
	return parseNotificationConfigurationXML(body)
}

func parseNotificationConfigurationJSON(body []byte) (state.S3NotificationConfiguration, error) {
	type filterRule struct {
		Name  string `json:"Name"`
		Value string `json:"Value"`
	}
	type keyFilter struct {
		FilterRules []filterRule `json:"FilterRules"`
	}
	type notifFilter struct {
		Key keyFilter `json:"Key"`
	}
	type lambdaCfg struct {
		ID                string      `json:"Id"`
		LambdaFunctionArn string      `json:"LambdaFunctionArn"`
		CloudFunction     string      `json:"CloudFunction"`
		Events            []string    `json:"Events"`
		Filter            notifFilter `json:"Filter"`
	}
	type topicCfg struct {
		ID       string      `json:"Id"`
		TopicArn string      `json:"TopicArn"`
		Topic    string      `json:"Topic"`
		Events   []string    `json:"Events"`
		Filter   notifFilter `json:"Filter"`
	}
	var doc struct {
		LambdaFunctionConfigurations []lambdaCfg `json:"LambdaFunctionConfigurations"`
		TopicConfigurations          []topicCfg  `json:"TopicConfigurations"`
		CloudFunctionConfigurations  []lambdaCfg `json:"CloudFunctionConfigurations"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return state.S3NotificationConfiguration{}, err
	}

	prefixSuffix := func(f notifFilter) (prefix, suffix string) {
		for _, rule := range f.Key.FilterRules {
			switch strings.ToLower(strings.TrimSpace(rule.Name)) {
			case "prefix":
				prefix = rule.Value
			case "suffix":
				suffix = rule.Value
			}
		}
		return prefix, suffix
	}

	out := state.S3NotificationConfiguration{
		LambdaFunctionConfigurations: make([]state.S3LambdaFunctionConfiguration, 0,
			len(doc.LambdaFunctionConfigurations)+len(doc.CloudFunctionConfigurations)),
		TopicConfigurations: make([]state.S3TopicConfiguration, 0, len(doc.TopicConfigurations)),
	}
	appendLambda := func(lc lambdaCfg) {
		arn := strings.TrimSpace(lc.LambdaFunctionArn)
		if arn == "" {
			arn = strings.TrimSpace(lc.CloudFunction)
		}
		prefix, suffix := prefixSuffix(lc.Filter)
		out.LambdaFunctionConfigurations = append(out.LambdaFunctionConfigurations, state.S3LambdaFunctionConfiguration{
			ID:                strings.TrimSpace(lc.ID),
			LambdaFunctionArn: arn,
			Events:            lc.Events,
			FilterPrefix:      prefix,
			FilterSuffix:      suffix,
		})
	}
	for _, lc := range doc.LambdaFunctionConfigurations {
		appendLambda(lc)
	}
	for _, lc := range doc.CloudFunctionConfigurations {
		appendLambda(lc)
	}
	for _, tc := range doc.TopicConfigurations {
		arn := strings.TrimSpace(tc.TopicArn)
		if arn == "" {
			arn = strings.TrimSpace(tc.Topic)
		}
		prefix, suffix := prefixSuffix(tc.Filter)
		out.TopicConfigurations = append(out.TopicConfigurations, state.S3TopicConfiguration{
			ID:           strings.TrimSpace(tc.ID),
			TopicArn:     arn,
			Events:       tc.Events,
			FilterPrefix: prefix,
			FilterSuffix: suffix,
		})
	}
	return out, nil
}

func parseNotificationConfigurationXML(body []byte) (state.S3NotificationConfiguration, error) {
	if len(body) == 0 {
		return state.S3NotificationConfiguration{}, nil
	}

	type lambdaCfg struct {
		ID                string   `xml:"Id"`
		LambdaFunctionArn string   `xml:"LambdaFunctionArn"`
		Events            []string `xml:"Event"`
		Filter            s3NotificationFilter `xml:"Filter"`
	}
	type topicCfg struct {
		ID       string   `xml:"Id"`
		TopicArn string   `xml:"Topic"`
		Events   []string `xml:"Event"`
		Filter   s3NotificationFilter `xml:"Filter"`
	}
	// Legacy AWS CLI/botocore serializes Lambda targets as CloudFunctionConfiguration.
	type cloudFunctionCfg struct {
		ID            string   `xml:"Id"`
		CloudFunction string   `xml:"CloudFunction"`
		Events        []string `xml:"Event"`
		Filter        s3NotificationFilter `xml:"Filter"`
	}
	type notificationConfiguration struct {
		XMLName  xml.Name           `xml:"NotificationConfiguration"`
		LambdaCf []lambdaCfg        `xml:"LambdaFunctionConfiguration"`
		TopicCf  []topicCfg         `xml:"TopicConfiguration"`
		CloudCf  []cloudFunctionCfg `xml:"CloudFunctionConfiguration"`
	}

	var doc notificationConfiguration
	if err := xml.Unmarshal(body, &doc); err != nil {
		return state.S3NotificationConfiguration{}, err
	}

	out := state.S3NotificationConfiguration{
		LambdaFunctionConfigurations: make([]state.S3LambdaFunctionConfiguration, 0, len(doc.LambdaCf)+len(doc.CloudCf)),
		TopicConfigurations:          make([]state.S3TopicConfiguration, 0, len(doc.TopicCf)),
	}

	for _, lc := range doc.LambdaCf {
		prefix, suffix := notificationFilterFromXML(lc.Filter)
		out.LambdaFunctionConfigurations = append(out.LambdaFunctionConfigurations, state.S3LambdaFunctionConfiguration{
			ID:                strings.TrimSpace(lc.ID),
			LambdaFunctionArn: strings.TrimSpace(lc.LambdaFunctionArn),
			Events:            lc.Events,
			FilterPrefix:      prefix,
			FilterSuffix:      suffix,
		})
	}
	for _, lc := range doc.CloudCf {
		prefix, suffix := notificationFilterFromXML(lc.Filter)
		out.LambdaFunctionConfigurations = append(out.LambdaFunctionConfigurations, state.S3LambdaFunctionConfiguration{
			ID:                strings.TrimSpace(lc.ID),
			LambdaFunctionArn: strings.TrimSpace(lc.CloudFunction),
			Events:            lc.Events,
			FilterPrefix:      prefix,
			FilterSuffix:      suffix,
		})
	}
	for _, tc := range doc.TopicCf {
		prefix, suffix := notificationFilterFromXML(tc.Filter)
		out.TopicConfigurations = append(out.TopicConfigurations, state.S3TopicConfiguration{
			ID:           strings.TrimSpace(tc.ID),
			TopicArn:     strings.TrimSpace(tc.TopicArn),
			Events:       tc.Events,
			FilterPrefix: prefix,
			FilterSuffix: suffix,
		})
	}
	return out, nil
}

func notificationFilterFromXML(f s3NotificationFilter) (prefix, suffix string) {
	for _, rule := range f.S3Key.Rules {
		switch strings.ToLower(strings.TrimSpace(rule.Name)) {
		case "prefix":
			prefix = rule.Value
		case "suffix":
			suffix = rule.Value
		}
	}
	return prefix, suffix
}

func notificationConfigurationToXML(cfg state.S3NotificationConfiguration) any {
	// AWS SDK GetBucketNotificationConfiguration deserializes CloudFunctionConfiguration only.
	type cloudFunctionCfg struct {
		ID            string                `xml:"Id,omitempty"`
		CloudFunction string                `xml:"CloudFunction"`
		Events        []string              `xml:"Event"`
		Filter        *s3NotificationFilter `xml:"Filter,omitempty"`
	}
	type topicCfg struct {
		ID       string   `xml:"Id,omitempty"`
		TopicArn string   `xml:"Topic"`
		Events   []string `xml:"Event"`
		Filter   *s3NotificationFilter `xml:"Filter,omitempty"`
	}
	type notificationConfiguration struct {
		XMLName  xml.Name           `xml:"NotificationConfiguration"`
		Xmlns    string             `xml:"xmlns,attr"`
		CloudCf  []cloudFunctionCfg `xml:"CloudFunctionConfiguration,omitempty"`
		TopicCf  []topicCfg         `xml:"TopicConfiguration,omitempty"`
	}

	doc := notificationConfiguration{Xmlns: xmlNamespace}
	for _, lc := range cfg.LambdaFunctionConfigurations {
		doc.CloudCf = append(doc.CloudCf, cloudFunctionCfg{
			ID:            lc.ID,
			CloudFunction: lc.LambdaFunctionArn,
			Events:        lc.Events,
			Filter:        notificationFilterToXML(lc.FilterPrefix, lc.FilterSuffix),
		})
	}
	for _, tc := range cfg.TopicConfigurations {
		doc.TopicCf = append(doc.TopicCf, topicCfg{
			ID:       tc.ID,
			TopicArn: tc.TopicArn,
			Events:   tc.Events,
			Filter:   notificationFilterToXML(tc.FilterPrefix, tc.FilterSuffix),
		})
	}
	return doc
}

func notificationFilterToXML(prefix, suffix string) *s3NotificationFilter {
	var rules []s3NotificationFilterRule
	if prefix != "" {
		rules = append(rules, s3NotificationFilterRule{Name: "prefix", Value: prefix})
	}
	if suffix != "" {
		rules = append(rules, s3NotificationFilterRule{Name: "suffix", Value: suffix})
	}
	if len(rules) == 0 {
		return nil
	}
	return &s3NotificationFilter{S3Key: s3NotificationS3KeyFilter{Rules: rules}}
}
