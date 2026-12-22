package s3

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

// Bucket sub-resource query parameters that the AWS Terraform provider (v5)
// reads after CreateBucket. We return minimal empty responses so the provider
// can complete its read cycle without error.
//
// Sub-resources that return 200 with an empty configuration:
//   versioning, location, accelerate, request_payer, object-lock, acl
//
// Sub-resources that return 404 NoSuchConfiguration (not configured on the bucket):
//   cors, lifecycle, replication, website, policy, logging, tagging,
//   encryption, intelligent-tiering, inventory, metrics, ownership-controls,
//   public_access_block

// isHeadBucketRequest returns true for HEAD /{bucket} with no sub-resource query,
// used by the Terraform provider's waiter after CreateBucket.
func isHeadBucketRequest(r *http.Request) bool {
	if r.Method != http.MethodHead {
		return false
	}
	if r.URL.RawQuery != "" {
		return false
	}
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		// Virtual-hosted HeadBucket is HEAD / ; HEAD /{key} is HeadObject.
		path := strings.Trim(r.URL.Path, "/")
		return path == ""
	}
	return hasSinglePathSegment(r.URL.Path)
}

func (h *Handler) headBucket(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	if _, err := h.Store.GetBucket(r.Context(), bucket); err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// isBucketSubResourceRequest returns true for GET/HEAD on a bucket path that
// carries a recognised sub-resource query parameter.
func isBucketSubResourceRequest(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) == "" {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	if !ok || bucket == "" {
		return false
	}
	if hasSinglePathSegment(r.URL.Path) {
		return true
	}
	// Virtual-hosted bucket config reads: GET /?policy on the bucket host.
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return strings.Trim(r.URL.Path, "/") == ""
	}
	return false
}

func bucketSubResource(rawQuery string) string {
	known := []string{
		"versioning", "location", "accelerate", "requestPayment",
		"object-lock", "acl", "cors", "lifecycle", "replication",
		"website", "policy", "logging", "tagging", "encryption",
		"intelligent-tiering", "inventory", "metrics",
		"ownershipControls", "publicAccessBlock",
		"notification", "policyStatus",
	}
	if rawQuery == "" {
		return ""
	}
	if q, err := url.ParseQuery(strings.ReplaceAll(rawQuery, ";", "&")); err == nil {
		for _, sr := range known {
			if _, ok := q[sr]; ok {
				return sr
			}
		}
	}
	for _, sr := range known {
		if rawQuery == sr || strings.HasPrefix(rawQuery, sr+"=") || strings.HasPrefix(rawQuery, sr+"&") {
			return sr
		}
	}
	return ""
}

func (h *Handler) bucketSubResourceGet(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	// Verify the bucket exists.
	if _, err := h.Store.GetBucket(r.Context(), bucket); err != nil {
		writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		return
	}

	sr := bucketSubResource(r.URL.RawQuery)
	switch sr {
	case "versioning":
		h.getBucketVersioning(w, r)
	case "location":
		h.getBucketLocation(w)
	case "accelerate":
		h.getBucketAccelerate(w)
	case "requestPayment":
		h.getBucketRequestPayment(w)
	case "object-lock":
		h.getObjectLockConfiguration(w)
	case "acl":
		h.getBucketACL(w)
	case "logging":
		h.getBucketLogging(w)
	case "replication":
		h.getBucketReplication(w)
	case "lifecycle":
		h.getBucketLifecycle(w, r)
	case "encryption":
		h.getBucketEncryption(w, r)
	case "tagging":
		h.getBucketTagging(w, r)
	case "notification":
		h.getBucketNotificationConfiguration(w, r)
	case "policy":
		h.getBucketPolicy(w, r)
	case "cors":
		h.getBucketCors(w, r)
	case "publicAccessBlock":
		h.getPublicAccessBlock(w, r)
	default:
		code, msg := bucketSubResourceNotConfiguredError(sr)
		writeError(w, http.StatusNotFound, code, msg)
	}
}

func bucketSubResourceNotConfiguredError(sr string) (code, msg string) {
	switch sr {
	case "cors":
		return "NoSuchCORSConfiguration", "The CORS configuration does not exist"
	case "lifecycle":
		return "NoSuchLifecycleConfiguration", "The lifecycle configuration does not exist"
	case "replication":
		return "NoSuchReplicationConfiguration", "The replication configuration does not exist"
	case "website":
		return "NoSuchWebsiteConfiguration", "The specified bucket does not have a website configuration"
	case "encryption", "tagging", "intelligent-tiering", "inventory", "metrics",
		"ownershipControls", "publicAccessBlock", "policyStatus":
		return "NoSuchConfiguration", "The specified bucket does not have a " + sr + " configuration"
	default:
		return "NoSuchConfiguration", "The specified bucket does not have a " + sr + " configuration"
	}
}

func (h *Handler) getBucketVersioning(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	status, err := h.Store.GetBucketVersioning(r.Context(), bucket)
	if err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket versioning")
		return
	}
	type VersioningConfiguration struct {
		XMLName xml.Name `xml:"VersioningConfiguration"`
		Xmlns   string   `xml:"xmlns,attr"`
		Status  string   `xml:"Status,omitempty"`
	}
	writeXML(w, http.StatusOK, VersioningConfiguration{Xmlns: xmlNamespace, Status: status})
}

func (h *Handler) putBucketVersioning(w http.ResponseWriter, r *http.Request) {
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
	var doc struct {
		Status string `xml:"Status"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
		return
	}
	status := strings.TrimSpace(doc.Status)
	if status != "Enabled" && status != "Suspended" {
		writeError(w, http.StatusBadRequest, "InvalidArgument", "Versioning status must be Enabled or Suspended.")
		return
	}
	if err := h.Store.PutBucketVersioning(r.Context(), bucket, status); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket versioning")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) getBucketLocation(w http.ResponseWriter) {
	type LocationConstraint struct {
		XMLName  xml.Name `xml:"LocationConstraint"`
		Xmlns    string   `xml:"xmlns,attr"`
		Location string   `xml:",chardata"`
	}
	loc := ""
	if h.Region != "us-east-1" {
		loc = h.Region
	}
	writeXML(w, http.StatusOK, LocationConstraint{Xmlns: xmlNamespace, Location: loc})
}

func (h *Handler) getBucketAccelerate(w http.ResponseWriter) {
	type AccelerateConfiguration struct {
		XMLName xml.Name `xml:"AccelerateConfiguration"`
		Xmlns   string   `xml:"xmlns,attr"`
		// Empty Status = acceleration not enabled.
	}
	writeXML(w, http.StatusOK, AccelerateConfiguration{Xmlns: xmlNamespace})
}

func (h *Handler) getBucketRequestPayment(w http.ResponseWriter) {
	type RequestPaymentConfiguration struct {
		XMLName xml.Name `xml:"RequestPaymentConfiguration"`
		Xmlns   string   `xml:"xmlns,attr"`
		Payer   string   `xml:"Payer"`
	}
	writeXML(w, http.StatusOK, RequestPaymentConfiguration{Xmlns: xmlNamespace, Payer: "BucketOwner"})
}

func (h *Handler) getObjectLockConfiguration(w http.ResponseWriter) {
	// Object lock not enabled — return 404 so provider treats it as absent.
	writeError(w, http.StatusNotFound, "ObjectLockConfigurationNotFoundError",
		"Object Lock configuration does not exist for this bucket.")
}

func (h *Handler) getBucketACL(w http.ResponseWriter) {
	type Grantee struct {
		XMLName     xml.Name `xml:"Grantee"`
		XSIType     string   `xml:"http://www.w3.org/2001/XMLSchema-instance type,attr"`
		ID          string   `xml:"ID"`
		DisplayName string   `xml:"DisplayName"`
	}
	type Grant struct {
		Grantee    Grantee `xml:"Grantee"`
		Permission string  `xml:"Permission"`
	}
	type Owner struct {
		ID          string `xml:"ID"`
		DisplayName string `xml:"DisplayName"`
	}
	type AccessControlPolicy struct {
		XMLName           xml.Name `xml:"AccessControlPolicy"`
		Xmlns             string   `xml:"xmlns,attr"`
		Owner             Owner    `xml:"Owner"`
		AccessControlList struct {
			Grant []Grant `xml:"Grant"`
		} `xml:"AccessControlList"`
	}

	policy := AccessControlPolicy{Xmlns: xmlNamespace}
	policy.Owner = Owner{ID: h.OwnerID, DisplayName: defaultDisplayName}
	policy.AccessControlList.Grant = []Grant{
		{
			Grantee:    Grantee{XSIType: "CanonicalUser", ID: h.OwnerID, DisplayName: defaultDisplayName},
			Permission: "FULL_CONTROL",
		},
	}
	writeXML(w, http.StatusOK, policy)
}

func (h *Handler) getBucketLogging(w http.ResponseWriter) {
	type BucketLoggingStatus struct {
		XMLName xml.Name `xml:"BucketLoggingStatus"`
		Xmlns   string   `xml:"xmlns,attr"`
	}
	writeXML(w, http.StatusOK, BucketLoggingStatus{Xmlns: xmlNamespace})
}

func (h *Handler) getBucketReplication(w http.ResponseWriter) {
	type ReplicationConfiguration struct {
		XMLName xml.Name `xml:"ReplicationConfiguration"`
		Xmlns   string   `xml:"xmlns,attr"`
	}
	writeXML(w, http.StatusOK, ReplicationConfiguration{Xmlns: xmlNamespace})
}

type lifecycleNoncurrentExpiration struct {
	NoncurrentDays int `xml:"NoncurrentDays"`
}

type lifecycleAbortMultipart struct {
	DaysAfterInitiation int `xml:"DaysAfterInitiation"`
}

type lifecycleFilter struct {
	Prefix string `xml:"Prefix,omitempty"`
}

type lifecycleRule struct {
	ID                             string                         `xml:"ID,omitempty"`
	Prefix                         string                         `xml:"Prefix,omitempty"`
	Filter                         *lifecycleFilter               `xml:"Filter"`
	Status                         string                         `xml:"Status"`
	NoncurrentVersionExpiration    *lifecycleNoncurrentExpiration `xml:"NoncurrentVersionExpiration,omitempty"`
	AbortIncompleteMultipartUpload *lifecycleAbortMultipart       `xml:"AbortIncompleteMultipartUpload,omitempty"`
}

const (
	// AWS SDK v2 reads this from the GET response header, not the XML body.
	// Terraform aws_s3_bucket_lifecycle_configuration (v5) DeepEquals that
	// value against the Put input (default all_storage_classes_128K).
	transitionDefaultMinimumObjectSizeHeader  = "x-amz-transition-default-minimum-object-size"
	transitionDefaultMinimumObjectSizeDefault = "all_storage_classes_128K"
)

type lifecycleConfiguration struct {
	XMLName                            xml.Name        `xml:"LifecycleConfiguration"`
	Xmlns                              string          `xml:"xmlns,attr"`
	TransitionDefaultMinimumObjectSize string          `xml:"TransitionDefaultMinimumObjectSize,omitempty"`
	Rule                               []lifecycleRule `xml:"Rule"`
}

func parseLifecycleXML(body []byte) (lifecycleConfiguration, error) {
	var doc lifecycleConfiguration
	if err := xml.Unmarshal(body, &doc); err != nil {
		return lifecycleConfiguration{}, err
	}
	if len(doc.Rule) == 0 {
		return lifecycleConfiguration{}, errors.New("lifecycle configuration has no rules")
	}
	return doc, nil
}

func (h *Handler) getBucketLifecycle(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	body, err := h.Store.GetBucketLifecycle(r.Context(), bucket)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3LifecycleNotFound):
			writeError(w, http.StatusNotFound, "NoSuchLifecycleConfiguration", "The lifecycle configuration does not exist")
		default:
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket lifecycle")
		}
		return
	}
	cfg, err := parseLifecycleXML([]byte(body))
	if err != nil {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
		return
	}
	tdmos := cfg.TransitionDefaultMinimumObjectSize
	if tdmos == "" {
		tdmos = transitionDefaultMinimumObjectSizeDefault
	}
	cfg.TransitionDefaultMinimumObjectSize = tdmos
	for i := range cfg.Rule {
		if cfg.Rule[i].Filter == nil && cfg.Rule[i].Prefix == "" {
			cfg.Rule[i].Filter = &lifecycleFilter{}
		}
	}
	cfg.Xmlns = xmlNamespace
	w.Header().Set(transitionDefaultMinimumObjectSizeHeader, tdmos)
	writeXML(w, http.StatusOK, cfg)
}

func (h *Handler) putBucketLifecycle(w http.ResponseWriter, r *http.Request) {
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
	cfg, err := parseLifecycleXML(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
		return
	}
	if tdmos := strings.TrimSpace(r.Header.Get(transitionDefaultMinimumObjectSizeHeader)); tdmos != "" {
		cfg.TransitionDefaultMinimumObjectSize = tdmos
	}
	storeBody := string(body)
	if cfg.TransitionDefaultMinimumObjectSize != "" {
		cfg.Xmlns = xmlNamespace
		if encoded, encErr := xml.Marshal(cfg); encErr == nil {
			storeBody = string(encoded)
		}
	}
	if err := h.Store.PutBucketLifecycle(r.Context(), bucket, storeBody); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket lifecycle")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) deleteBucketLifecycle(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	if err := h.Store.DeleteBucketLifecycle(r.Context(), bucket); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete bucket lifecycle")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getBucketEncryption(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	cfg, err := h.Store.GetBucketEncryption(r.Context(), bucket)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3EncryptionNotFound):
			writeError(w, http.StatusNotFound, "ServerSideEncryptionConfigurationNotFoundError", "The server side encryption configuration was not found")
		default:
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket encryption")
		}
		return
	}
	type applyDefault struct {
		SSEAlgorithm   string `xml:"SSEAlgorithm"`
		KMSMasterKeyID string `xml:"KMSMasterKeyID"`
	}
	type rule struct {
		ApplyServerSideEncryptionByDefault applyDefault `xml:"ApplyServerSideEncryptionByDefault"`
		BucketKeyEnabled                   bool         `xml:"BucketKeyEnabled"`
	}
	type serverSideEncryptionConfiguration struct {
		XMLName xml.Name `xml:"ServerSideEncryptionConfiguration"`
		Xmlns   string   `xml:"xmlns,attr"`
		Rule    rule     `xml:"Rule"`
	}
	ad := applyDefault{SSEAlgorithm: cfg.SSEAlgorithm}
	if cfg.KMSMasterKeyID != "" {
		ad.KMSMasterKeyID = cfg.KMSMasterKeyID
	}
	writeXML(w, http.StatusOK, serverSideEncryptionConfiguration{
		Xmlns: xmlNamespace,
		Rule: rule{
			ApplyServerSideEncryptionByDefault: ad,
			BucketKeyEnabled:                   cfg.BucketKeyEnabled,
		},
	})
}

type kmsKeyResolver interface {
	GetKey(ctx context.Context, keyIDOrARN string) (*state.StoredKMSKey, error)
}

func (h *Handler) putBucketEncryption(w http.ResponseWriter, r *http.Request) {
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
	var doc struct {
		Rule struct {
			ApplyServerSideEncryptionByDefault struct {
				SSEAlgorithm   string `xml:"SSEAlgorithm"`
				KMSMasterKeyID string `xml:"KMSMasterKeyID"`
			} `xml:"ApplyServerSideEncryptionByDefault"`
			BucketKeyEnabled bool `xml:"BucketKeyEnabled"`
		} `xml:"Rule"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
		return
	}
	algo := strings.TrimSpace(doc.Rule.ApplyServerSideEncryptionByDefault.SSEAlgorithm)
	if algo == "" {
		algo = "AES256"
	}
	kmsKeyID := strings.TrimSpace(doc.Rule.ApplyServerSideEncryptionByDefault.KMSMasterKeyID)
	switch algo {
	case "AES256":
		kmsKeyID = ""
	case "aws:kms":
		if resolver, ok := h.Store.(kmsKeyResolver); ok && kmsKeyID != "" {
			if _, err := resolver.GetKey(r.Context(), kmsKeyID); err != nil {
				writeError(w, http.StatusBadRequest, "InvalidArgument", "AWS KMS key "+kmsKeyID+" does not exist or is not available.")
				return
			}
		}
	default:
		writeError(w, http.StatusBadRequest, "InvalidArgument", "Supported SSEAlgorithm values: AES256, aws:kms.")
		return
	}
	if err := h.Store.PutBucketEncryption(r.Context(), bucket, state.S3BucketEncryptionConfiguration{
		SSEAlgorithm:     algo,
		KMSMasterKeyID: kmsKeyID,
		BucketKeyEnabled: doc.Rule.BucketKeyEnabled,
	}); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket encryption")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) deleteBucketEncryption(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	if err := h.Store.DeleteBucketEncryption(r.Context(), bucket); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete bucket encryption")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getBucketTagging(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	tags, err := h.Store.GetBucketTagging(r.Context(), bucket)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3TagSetNotFound):
			writeError(w, http.StatusNotFound, "NoSuchTagSet", "The TagSet does not exist")
		default:
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket tagging")
		}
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
	out := tagging{Xmlns: xmlNamespace}
	for _, t := range tags {
		out.TagSet.Tag = append(out.TagSet.Tag, tag{Key: t.Key, Value: t.Value})
	}
	writeXML(w, http.StatusOK, out)
}

func (h *Handler) putBucketTagging(w http.ResponseWriter, r *http.Request) {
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
	var doc struct {
		TagSet struct {
			Tag []struct {
				Key   string `xml:"Key"`
				Value string `xml:"Value"`
			} `xml:"Tag"`
		} `xml:"TagSet"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
		return
	}
	tags := make([]state.S3BucketTag, 0, len(doc.TagSet.Tag))
	for _, t := range doc.TagSet.Tag {
		key := strings.TrimSpace(t.Key)
		if key == "" {
			writeError(w, http.StatusBadRequest, "InvalidArgument", "Tag key cannot be empty.")
			return
		}
		tags = append(tags, state.S3BucketTag{Key: key, Value: t.Value})
	}
	if len(tags) == 0 {
		writeError(w, http.StatusBadRequest, "InvalidArgument", "The TagSet must contain at least one Tag.")
		return
	}
	if err := h.Store.PutBucketTagging(r.Context(), bucket, tags); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket tagging")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) deleteBucketTagging(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}
	if err := h.Store.DeleteBucketTagging(r.Context(), bucket); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete bucket tagging")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeXML(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(code)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(v)
}
