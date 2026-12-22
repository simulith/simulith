package s3

import (
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
)

var bucketNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

// Handles reports whether r should be served by the S3 REST handler.
func (h *Handler) Handles(r *http.Request) bool {
	return IsS3Request(r)
}

const lambdaAPIPrefix = "/2015-03-31/"

// IsS3Request detects S3 REST calls (distinct from AWS JSON POST /).
func IsS3Request(r *http.Request) bool {
	if r == nil {
		return false
	}
	if strings.HasPrefix(r.URL.Path, lambdaAPIPrefix) {
		return false
	}
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc == serviceName {
		return true
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" {
		switch id {
		case "ListBuckets", "CreateBucket", "DeleteBucket", "ListObjects", "ListObjectsV2", "ListObjectVersions",
			"PutObject", "GetObject", "HeadObject", "DeleteObject", "CopyObject", "DeleteObjects",
			"CreateMultipartUpload", "UploadPart", "CompleteMultipartUpload", "AbortMultipartUpload",
			"PutBucketNotification", "GetBucketNotification",
			"PutBucketPolicy", "GetBucketPolicy", "DeleteBucketPolicy",
			"PutPublicAccessBlock", "GetPublicAccessBlock", "DeletePublicAccessBlock",
			"PutBucketVersioning", "GetBucketVersioning",
			"PutBucketEncryption", "GetBucketEncryption", "DeleteBucketEncryption",
			"PutBucketLifecycleConfiguration", "GetBucketLifecycleConfiguration", "DeleteBucketLifecycle",
			"PutBucketTagging", "GetBucketTagging", "DeleteBucketTagging",
			"PutBucketCors", "GetBucketCors", "DeleteBucketCors":
			return true
		}
	}
	host := strings.ToLower(r.Host)
	if strings.Contains(host, ".s3.") || strings.HasPrefix(host, "s3.") {
		return true
	}
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return true
	}
	switch r.Method {
	case http.MethodPut, http.MethodDelete:
		if hasSinglePathSegment(r.URL.Path) && bucketSubResource(r.URL.RawQuery) != "" {
			return true
		}
		if hasSinglePathSegment(r.URL.Path) || hasObjectPath(r) {
			return true
		}
	case http.MethodPost:
		if isDeleteObjectsPath(r) || isCreateMultipartUploadPath(r) || isCompleteMultipartUploadPath(r) {
			return true
		}
	case http.MethodGet, http.MethodHead:
		if hasObjectPath(r) || isListObjectsV2Path(r) || isListObjectVersionsPath(r) {
			return true
		}
		if isBucketSubResourceRequest(r) {
			return true
		}
		if hasSinglePathSegment(r.URL.Path) && bucketSubResource(r.URL.RawQuery) != "" {
			return true
		}
	}
	return false
}

func isListBucketsRequest(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	// Virtual-hosted bucket operations use GET /?subresource on the bucket host.
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return false
	}
	path := r.URL.Path
	if path != "" && path != "/" {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "" {
		return false
	}
	if strings.EqualFold(r.URL.Query().Get("x-id"), "ListBuckets") {
		return true
	}
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc == serviceName {
		return true
	}
	return false
}

func isCreateBucketRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "CreateBucket") {
		return false
	}
	if isPathStyleBucketOnly(r) {
		return true
	}
	// AWS SDK / Terraform create buckets with virtual-hosted style: PUT / on the bucket host.
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return strings.Trim(r.URL.Path, "/") == ""
	}
	return false
}

// isBucketLevelRequest is true for path-style /{bucket} or virtual-hosted / on the bucket host.
func isBucketLevelRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if hasSinglePathSegment(r.URL.Path) {
		return true
	}
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return strings.Trim(r.URL.Path, "/") == ""
	}
	return false
}

func isPutBucketPolicyRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "policy" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "PutBucketPolicy") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isDeleteBucketPolicyRequest(r *http.Request) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "policy" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "DeleteBucketPolicy") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isPutPublicAccessBlockRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "publicAccessBlock" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "PutPublicAccessBlock") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isDeletePublicAccessBlockRequest(r *http.Request) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "publicAccessBlock" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "DeletePublicAccessBlock") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isPutBucketSubResourceRequest(r *http.Request, subResource, xID string) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != subResource {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, xID) {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isPutBucketVersioningRequest(r *http.Request) bool {
	return isPutBucketSubResourceRequest(r, "versioning", "PutBucketVersioning")
}

func isPutBucketEncryptionRequest(r *http.Request) bool {
	return isPutBucketSubResourceRequest(r, "encryption", "PutBucketEncryption")
}

func isPutBucketLifecycleRequest(r *http.Request) bool {
	return isPutBucketSubResourceRequest(r, "lifecycle", "PutBucketLifecycleConfiguration")
}

func isPutBucketTaggingRequest(r *http.Request) bool {
	return isPutBucketSubResourceRequest(r, "tagging", "PutBucketTagging")
}

func isPutBucketCorsRequest(r *http.Request) bool {
	return isPutBucketSubResourceRequest(r, "cors", "PutBucketCors")
}

func isDeleteBucketSubResourceRequest(r *http.Request, subResource, xID string) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != subResource {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, xID) {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isDeleteBucketEncryptionRequest(r *http.Request) bool {
	return isDeleteBucketSubResourceRequest(r, "encryption", "DeleteBucketEncryption")
}

func isDeleteBucketLifecycleRequest(r *http.Request) bool {
	return isDeleteBucketSubResourceRequest(r, "lifecycle", "DeleteBucketLifecycle")
}

func isDeleteBucketTaggingRequest(r *http.Request) bool {
	return isDeleteBucketSubResourceRequest(r, "tagging", "DeleteBucketTagging")
}

func isDeleteBucketCorsRequest(r *http.Request) bool {
	return isDeleteBucketSubResourceRequest(r, "cors", "DeleteBucketCors")
}

func isPutBucketNotificationRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !isBucketLevelRequest(r) {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "notification" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" &&
		!strings.EqualFold(id, "PutBucketNotification") &&
		!strings.EqualFold(id, "PutBucketNotificationConfiguration") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isDeleteBucketRequest(r *http.Request) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	if bucketSubResource(r.URL.RawQuery) != "" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "DeleteBucket") {
		return false
	}
	if isPathStyleBucketOnly(r) {
		return true
	}
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return strings.Trim(r.URL.Path, "/") == ""
	}
	return false
}

func isPutObjectRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if copySource := strings.TrimSpace(r.Header.Get("x-amz-copy-source")); copySource != "" {
		return false
	}
	if isUploadPartQuery(r.URL.Query()) {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "PutObject") {
		return false
	}
	return true
}

func isCopyObjectRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	copySource := strings.TrimSpace(r.Header.Get("x-amz-copy-source"))
	if copySource == "" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "CopyObject") {
		return false
	}
	return true
}

func isDeleteObjectsRequest(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if !hasSinglePathSegment(r.URL.Path) {
		return false
	}
	if _, ok := r.URL.Query()["delete"]; !ok {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "DeleteObjects") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isDeleteObjectsPath(r *http.Request) bool {
	if r == nil || r.Method != http.MethodPost {
		return false
	}
	return isDeleteObjectsRequest(r)
}

func isGetObjectRequest(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "GetObject") {
		return false
	}
	return true
}

func isHeadObjectRequest(r *http.Request) bool {
	if r.Method != http.MethodHead {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "HeadObject") {
		return false
	}
	return true
}

func isDeleteObjectRequest(r *http.Request) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if _, ok := r.URL.Query()["uploadId"]; ok {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "DeleteObject") {
		return false
	}
	return true
}

func isListObjectVersionsRequest(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if !isListObjectVersionsPath(r) {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "ListObjectVersions") {
		return false
	}
	return true
}

func isListObjectVersionsPath(r *http.Request) bool {
	if r == nil || r.Method != http.MethodGet {
		return false
	}
	if hasObjectPath(r) {
		return false
	}
	_, hasVersions := r.URL.Query()["versions"]
	xid := strings.TrimSpace(r.URL.Query().Get("x-id"))
	if !hasVersions && !strings.EqualFold(xid, "ListObjectVersions") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isListObjectsRequest(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if hasObjectPath(r) {
		return false
	}
	q := r.URL.Query()
	if strings.TrimSpace(q.Get("list-type")) == "2" {
		return false
	}
	if _, ok := q["versions"]; ok {
		return false
	}
	if _, ok := q["uploads"]; ok {
		return false
	}
	xid := strings.TrimSpace(q.Get("x-id"))
	if xid != "" && !strings.EqualFold(xid, "ListObjects") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func isListObjectsV2Request(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if !isListObjectsV2Path(r) {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "ListObjectsV2") {
		return false
	}
	return true
}

func isListObjectsV2Path(r *http.Request) bool {
	if r == nil || r.Method != http.MethodGet {
		return false
	}
	if hasObjectPath(r) {
		return false
	}
	listType := strings.TrimSpace(r.URL.Query().Get("list-type"))
	xid := strings.TrimSpace(r.URL.Query().Get("x-id"))
	if listType != "2" && !strings.EqualFold(xid, "ListObjectsV2") {
		return false
	}
	bucket, ok := bucketFromRequest(r)
	return ok && validBucketName(bucket)
}

func hasObjectPath(r *http.Request) bool {
	if r == nil {
		return false
	}
	if bucket, key, ok := objectFromRequest(r); ok && validBucketName(bucket) && key != "" {
		return true
	}
	return false
}

func objectFromRequest(r *http.Request) (bucket, key string, ok bool) {
	// Virtual-hosted requests must win over path-style parsing. Otherwise
	// GET /assets/app.js on Host: bucket.127.0.0.1.sslip.io is misread as
	// path-style bucket "assets" (NoSuchBucket).
	if bucket, ok = bucketFromVirtualHost(r.Host); ok {
		key = strings.TrimPrefix(r.URL.Path, "/")
		if key == "" {
			return "", "", false
		}
		return bucket, key, true
	}
	if bucket, key, ok = objectFromPathStyle(r.URL.Path); ok {
		return bucket, key, true
	}
	return "", "", false
}

func objectFromPathStyle(path string) (bucket, key string, ok bool) {
	path = strings.TrimPrefix(path, "/")
	if path == "" || !strings.Contains(path, "/") {
		return "", "", false
	}
	parts := strings.SplitN(path, "/", 2)
	bucket = parts[0]
	key = parts[1]
	if bucket == "" || key == "" {
		return "", "", false
	}
	return bucket, key, true
}

func hasSinglePathSegment(path string) bool {
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")
	return path != "" && !strings.Contains(path, "/")
}

// isPathStyleBucketOnly is /{bucket} on the endpoint host. Virtual-hosted
// /{key} (Host: <bucket>.localhost) is an object path, not Create/Head/DeleteBucket.
func isPathStyleBucketOnly(r *http.Request) bool {
	if r == nil || !hasSinglePathSegment(r.URL.Path) {
		return false
	}
	if _, ok := bucketFromVirtualHost(r.Host); ok {
		return false
	}
	return true
}

func bucketFromRequest(r *http.Request) (string, bool) {
	if hasSinglePathSegment(r.URL.Path) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		path = strings.TrimSuffix(path, "/")
		return normalizeBucketName(path)
	}
	return bucketFromVirtualHost(r.Host)
}

func bucketFromVirtualHost(host string) (string, bool) {
	if idx := strings.Index(host, ":"); idx >= 0 {
		host = host[:idx]
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || host == "s3" || strings.HasPrefix(host, "s3.") {
		return "", false
	}
	if before, _, ok := strings.Cut(host, ".s3."); ok && before != "" {
		return normalizeBucketName(before)
	}
	if strings.HasSuffix(host, ".s3.amazonaws.com") {
		name := strings.TrimSuffix(host, ".s3.amazonaws.com")
		return normalizeBucketName(name)
	}
	if name, ok := bucketFromLocalVirtualHost(host); ok {
		return normalizeBucketName(name)
	}
	return "", false
}

// bucketFromLocalVirtualHost extracts the bucket from loopback virtual-hosted
// names Terraform uses when use_path_style is unset: <bucket>.localhost and
// <bucket>.<ip>.sslip.io / nip.io. Raw IPs and bare localhost are path-style.
func bucketFromLocalVirtualHost(host string) (string, bool) {
	if host == "localhost" || net.ParseIP(host) != nil {
		return "", false
	}
	if strings.HasSuffix(host, ".localhost") {
		name := strings.TrimSuffix(host, ".localhost")
		if name == "" {
			return "", false
		}
		return name, true
	}
	for _, suffix := range []string{".sslip.io", ".nip.io"} {
		if !strings.HasSuffix(host, suffix) {
			continue
		}
		rest := strings.TrimSuffix(host, suffix)
		if rest == "" || ipv4Like(rest) {
			return "", false
		}
		idx := strings.IndexByte(rest, '.')
		if idx <= 0 {
			return "", false
		}
		candidate := rest[:idx]
		remainder := rest[idx+1:]
		if ipv4Like(remainder) {
			return candidate, true
		}
	}
	return "", false
}

func ipv4Like(s string) bool {
	if ip := net.ParseIP(s); ip != nil && ip.To4() != nil {
		return true
	}
	dashed := strings.ReplaceAll(s, "-", ".")
	ip := net.ParseIP(dashed)
	return ip != nil && ip.To4() != nil
}

func normalizeBucketName(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !bucketNamePattern.MatchString(name) {
		return "", false
	}
	if strings.Contains(name, "..") {
		return "", false
	}
	return name, true
}

func validBucketName(name string) bool {
	_, ok := normalizeBucketName(name)
	return ok
}

func isUploadPartQuery(q map[string][]string) bool {
	if q == nil {
		return false
	}
	if _, ok := q["uploadId"]; !ok {
		return false
	}
	if _, ok := q["partNumber"]; !ok {
		return false
	}
	return true
}

func isCreateMultipartUploadRequest(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if _, ok := r.URL.Query()["uploads"]; !ok {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "CreateMultipartUpload") {
		return false
	}
	return true
}

func isCreateMultipartUploadPath(r *http.Request) bool {
	return isCreateMultipartUploadRequest(r)
}

func isUploadPartRequest(r *http.Request) bool {
	if r.Method != http.MethodPut {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if !isUploadPartQuery(r.URL.Query()) {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "UploadPart") {
		return false
	}
	return true
}

func isCompleteMultipartUploadRequest(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	if _, ok := r.URL.Query()["uploads"]; ok {
		return false
	}
	uploadID := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	if uploadID == "" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "CompleteMultipartUpload") {
		return false
	}
	return true
}

func isCompleteMultipartUploadPath(r *http.Request) bool {
	return isCompleteMultipartUploadRequest(r)
}

func isAbortMultipartUploadRequest(r *http.Request) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	if !hasObjectPath(r) {
		return false
	}
	uploadID := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	if uploadID == "" {
		return false
	}
	if id := strings.TrimSpace(r.URL.Query().Get("x-id")); id != "" && !strings.EqualFold(id, "AbortMultipartUpload") {
		return false
	}
	return true
}
