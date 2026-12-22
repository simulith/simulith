package s3

import (
	"encoding/xml"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) listObjectsV2(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid bucket path.")
		return
	}

	prefix := r.URL.Query().Get("prefix")
	maxKeys := parseMaxKeys(r.URL.Query().Get("max-keys"))
	continuationToken := strings.TrimSpace(r.URL.Query().Get("continuation-token"))

	page, err := h.Store.ListObjectsV2(r.Context(), bucket, prefix, maxKeys, continuationToken)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidArgument", "Invalid continuation token.")
		default:
			h.Logger.Error("s3 ListObjectsV2 failed", "bucket", bucket, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to list objects")
		}
		return
	}

	type contentsEntry struct {
		Key          string `xml:"Key"`
		LastModified string `xml:"LastModified"`
		ETag         string `xml:"ETag"`
		Size         int64  `xml:"Size"`
		StorageClass string `xml:"StorageClass"`
	}
	type result struct {
		XMLName               xml.Name        `xml:"ListBucketResult"`
		xmlns                 string          `xml:"xmlns,attr"`
		Name                  string          `xml:"Name"`
		Prefix                string          `xml:"Prefix"`
		KeyCount              int             `xml:"KeyCount"`
		MaxKeys               int             `xml:"MaxKeys"`
		IsTruncated           bool            `xml:"IsTruncated"`
		NextContinuationToken string          `xml:"NextContinuationToken,omitempty"`
		Contents              []contentsEntry `xml:"Contents"`
	}

	effectiveMax := maxKeys
	if effectiveMax <= 0 {
		effectiveMax = 1000
	}
	payload := result{
		xmlns:       xmlNamespace,
		Name:        bucket,
		Prefix:      prefix,
		KeyCount:    len(page.Objects),
		MaxKeys:     effectiveMax,
		IsTruncated: page.IsTruncated,
	}
	if page.IsTruncated {
		payload.NextContinuationToken = page.NextContinuationToken
	}
	for _, obj := range page.Objects {
		payload.Contents = append(payload.Contents, contentsEntry{
			Key:          obj.Key,
			LastModified: obj.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
			ETag:         formatETag(obj.ETag),
			Size:         obj.Size,
			StorageClass: "STANDARD",
		})
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(payload)
}

func (h *Handler) listObjects(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid bucket path.")
		return
	}

	prefix := r.URL.Query().Get("prefix")
	marker := strings.TrimSpace(r.URL.Query().Get("marker"))
	maxKeys := parseMaxKeys(r.URL.Query().Get("max-keys"))

	page, err := h.Store.ListObjectVersions(r.Context(), bucket, prefix, maxKeys, marker)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidArgument", "Invalid marker.")
		default:
			h.Logger.Error("s3 ListObjects failed", "bucket", bucket, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to list objects")
		}
		return
	}

	type contentsEntry struct {
		Key          string `xml:"Key"`
		LastModified string `xml:"LastModified"`
		ETag         string `xml:"ETag"`
		Size         int64  `xml:"Size"`
		StorageClass string `xml:"StorageClass"`
	}
	type result struct {
		XMLName     xml.Name        `xml:"ListBucketResult"`
		Xmlns       string          `xml:"xmlns,attr"`
		Name        string          `xml:"Name"`
		Prefix      string          `xml:"Prefix"`
		Marker      string          `xml:"Marker"`
		MaxKeys     int             `xml:"MaxKeys"`
		IsTruncated bool            `xml:"IsTruncated"`
		NextMarker  string          `xml:"NextMarker,omitempty"`
		Contents    []contentsEntry `xml:"Contents"`
	}

	effectiveMax := maxKeys
	if effectiveMax <= 0 {
		effectiveMax = 1000
	}
	payload := result{
		Xmlns:       xmlNamespace,
		Name:        bucket,
		Prefix:      prefix,
		Marker:      marker,
		MaxKeys:     effectiveMax,
		IsTruncated: page.IsTruncated,
	}
	if page.IsTruncated {
		payload.NextMarker = page.NextKeyMarker
	}
	for _, obj := range page.Objects {
		payload.Contents = append(payload.Contents, contentsEntry{
			Key:          obj.Key,
			LastModified: obj.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
			ETag:         formatETag(obj.ETag),
			Size:         obj.Size,
			StorageClass: "STANDARD",
		})
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(payload)
}

func (h *Handler) listObjectVersions(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid bucket path.")
		return
	}

	prefix := r.URL.Query().Get("prefix")
	maxKeys := parseMaxKeys(r.URL.Query().Get("max-keys"))
	keyMarker := strings.TrimSpace(r.URL.Query().Get("key-marker"))

	page, err := h.Store.ListObjectVersions(r.Context(), bucket, prefix, maxKeys, keyMarker)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidArgument", "Invalid key marker.")
		default:
			h.Logger.Error("s3 ListObjectVersions failed", "bucket", bucket, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to list object versions")
		}
		return
	}

	type versionEntry struct {
		Key          string `xml:"Key"`
		VersionID    string `xml:"VersionId"`
		IsLatest     bool   `xml:"IsLatest"`
		LastModified string `xml:"LastModified"`
		ETag         string `xml:"ETag"`
		Size         int64  `xml:"Size"`
		StorageClass string `xml:"StorageClass"`
	}
	type result struct {
		XMLName             xml.Name       `xml:"ListVersionsResult"`
		Xmlns               string         `xml:"xmlns,attr"`
		Name                string         `xml:"Name"`
		Prefix              string         `xml:"Prefix"`
		KeyMarker           string         `xml:"KeyMarker"`
		VersionIdMarker     string         `xml:"VersionIdMarker"`
		MaxKeys             int            `xml:"MaxKeys"`
		IsTruncated         bool           `xml:"IsTruncated"`
		NextKeyMarker       string         `xml:"NextKeyMarker,omitempty"`
		NextVersionIdMarker string         `xml:"NextVersionIdMarker,omitempty"`
		Versions            []versionEntry `xml:"Version"`
	}

	effectiveMax := maxKeys
	if effectiveMax <= 0 {
		effectiveMax = 1000
	}
	payload := result{
		Xmlns:       xmlNamespace,
		Name:        bucket,
		Prefix:      prefix,
		KeyMarker:   keyMarker,
		MaxKeys:     effectiveMax,
		IsTruncated: page.IsTruncated,
	}
	if page.IsTruncated {
		payload.NextKeyMarker = page.NextKeyMarker
		if len(page.Objects) > 0 {
			payload.NextVersionIdMarker = page.Objects[len(page.Objects)-1].VersionID
		}
	}
	for _, obj := range page.Objects {
		vid := obj.VersionID
		if vid == "" {
			vid = state.S3NullVersionID
		}
		payload.Versions = append(payload.Versions, versionEntry{
			Key:          obj.Key,
			VersionID:    vid,
			IsLatest:     true,
			LastModified: obj.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
			ETag:         formatETag(obj.ETag),
			Size:         obj.Size,
			StorageClass: "STANDARD",
		})
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(payload)
}

func parseMaxKeys(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
