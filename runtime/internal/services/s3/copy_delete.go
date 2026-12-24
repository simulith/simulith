package s3

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) copyObject(w http.ResponseWriter, r *http.Request) {
	destBucket, destKey, ok := objectFromRequest(r)
	if !ok || !validBucketName(destBucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid destination object path.")
		return
	}

	srcBucket, srcKey, ok := parseCopySource(r.Header.Get("x-amz-copy-source"))
	if !ok {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid x-amz-copy-source header.")
		return
	}

	obj, err := h.Store.CopyObject(r.Context(), destBucket, destKey, srcBucket, srcKey)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3ObjectNotFound):
			writeError(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidRequest", "The specified key is not valid.")
		default:
			h.Logger.Error("s3 CopyObject failed",
				"srcBucket", srcBucket, "srcKey", srcKey,
				"destBucket", destBucket, "destKey", destKey, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to copy object")
		}
		return
	}

	type copyObjectResult struct {
		XMLName      xml.Name `xml:"CopyObjectResult"`
		Xmlns        string   `xml:"xmlns,attr"`
		LastModified string   `xml:"LastModified"`
		ETag         string   `xml:"ETag"`
	}

	etag := formatETag(obj.ETag)
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	_ = xml.NewEncoder(w).Encode(copyObjectResult{
		Xmlns:        xmlNamespace,
		LastModified: obj.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
		ETag:         etag,
	})
}

func (h *Handler) deleteObjects(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.Logger.Error("s3 DeleteObjects read body failed", "bucket", bucket, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to read request body")
		return
	}

	type deleteRequest struct {
		XMLName xml.Name `xml:"Delete"`
		Quiet   bool     `xml:"Quiet"`
		Objects []struct {
			Key       string `xml:"Key"`
			VersionID string `xml:"VersionId"`
		} `xml:"Object"`
	}
	var req deleteRequest
	if len(body) > 0 {
		if err := xml.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
			return
		}
	}

	objects := make([]state.S3DeleteObject, 0, len(req.Objects))
	for _, o := range req.Objects {
		objects = append(objects, state.S3DeleteObject{Key: o.Key, VersionID: o.VersionID})
	}

	deleted, err := h.Store.DeleteObjects(r.Context(), bucket, objects)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidRequest", "The specified key is not valid.")
		default:
			if strings.Contains(err.Error(), "too many keys") {
				writeError(w, http.StatusBadRequest, "InvalidRequest", err.Error())
				return
			}
			h.Logger.Error("s3 DeleteObjects failed", "bucket", bucket, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete objects")
		}
		return
	}

	type deletedEntry struct {
		Key       string `xml:"Key"`
		VersionID string `xml:"VersionId,omitempty"`
	}
	type deleteResult struct {
		XMLName xml.Name       `xml:"DeleteResult"`
		Xmlns   string         `xml:"xmlns,attr"`
		Deleted []deletedEntry `xml:"Deleted"`
	}

	result := deleteResult{Xmlns: xmlNamespace}
	if !req.Quiet {
		for _, obj := range deleted {
			result.Deleted = append(result.Deleted, deletedEntry{Key: obj.Key, VersionID: obj.VersionID})
		}
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(result)
}

func parseCopySource(raw string) (bucket, key string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	raw = strings.TrimPrefix(raw, "/")
	if v := parseCopySourceVersionQuery(raw); v.found {
		raw = v.pathWithoutQuery
	}
	parts := strings.SplitN(raw, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	bucket, ok = normalizeBucketName(parts[0])
	if !ok {
		return "", "", false
	}
	return bucket, parts[1], true
}

type copySourceVersionTrim struct {
	pathWithoutQuery string
	found            bool
}

// parseCopySourceVersionQuery strips only an unencoded ?versionId= query suffix.
func parseCopySourceVersionQuery(raw string) copySourceVersionTrim {
	lower := strings.ToLower(raw)
	const needle = "?versionid="
	if i := strings.LastIndex(lower, needle); i >= 0 {
		return copySourceVersionTrim{pathWithoutQuery: raw[:i], found: true}
	}
	return copySourceVersionTrim{pathWithoutQuery: raw, found: false}
}
