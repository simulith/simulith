package s3

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) putObject(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}

	body, err := readDecodedObjectBody(r)
	if err != nil {
		if errors.Is(err, ErrMalformedAWSChunked) {
			writeError(w, http.StatusBadRequest, "InvalidRequest", "malformed aws-chunked request body")
			return
		}
		h.Logger.Error("s3 PutObject read body failed", "bucket", bucket, "key", key, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to read object body")
		return
	}

	contentType := r.Header.Get("Content-Type")
	obj, err := h.Store.PutObject(r.Context(), bucket, key, body, contentType)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidRequest", "The specified key is not valid.")
		case errors.Is(err, state.ErrS3DiskPathCollision):
			writeError(w, http.StatusConflict, "Conflict", "The object path conflicts with another key.")
		default:
			h.Logger.Error("s3 PutObject failed", "bucket", bucket, "key", key, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to put object")
		}
		return
	}

	w.Header().Set("ETag", formatETag(obj.ETag))
	if obj.VersionID != "" {
		w.Header().Set("x-amz-version-id", obj.VersionID)
	}
	h.dispatchObjectCreatedNotifications(r.Context(), bucket, key, obj, "ObjectCreated:Put")
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) getObject(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}
	if objectSubResource(r.URL.RawQuery) != "" {
		writeError(w, http.StatusNotImplemented, "NotImplemented", "S3 operation not implemented")
		return
	}

	obj, err := h.Store.HeadObject(r.Context(), bucket, key)
	if err != nil {
		writeObjectError(w, h, bucket, key, err)
		return
	}
	if rng := strings.TrimSpace(r.Header.Get("Range")); rng != "" {
		start, end, rangeErr := parseObjectRange(rng, obj.Size)
		if rangeErr != nil {
			writeError(w, http.StatusRequestedRangeNotSatisfiable, "InvalidRange", "The requested range is not satisfiable.")
			return
		}
		body, readErr := h.Store.ReadS3ObjectRange(r.Context(), bucket, obj, start, end)
		if readErr != nil {
			writeObjectError(w, h, bucket, key, readErr)
			return
		}
		writeObjectRangeResponse(w, obj, body, start, end)
		return
	}

	_, body, err := h.Store.GetObject(r.Context(), bucket, key)
	if err != nil {
		writeObjectError(w, h, bucket, key, err)
		return
	}

	writeObjectResponse(w, obj, body)
}

func (h *Handler) headObject(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}

	obj, err := h.Store.HeadObject(r.Context(), bucket, key)
	if err != nil {
		writeObjectError(w, h, bucket, key, err)
		return
	}
	if rng := strings.TrimSpace(r.Header.Get("Range")); rng != "" {
		start, end, rangeErr := parseObjectRange(rng, obj.Size)
		if rangeErr != nil {
			writeError(w, http.StatusRequestedRangeNotSatisfiable, "InvalidRange", "The requested range is not satisfiable.")
			return
		}
		writeObjectRangeHeaders(w, obj, start, end)
		w.WriteHeader(http.StatusPartialContent)
		return
	}

	writeObjectHeaders(w, obj)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) deleteObject(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}

	var err error
	if versionID := strings.TrimSpace(r.URL.Query().Get("versionId")); versionID != "" {
		_, err = h.Store.DeleteObjects(r.Context(), bucket, []state.S3DeleteObject{{Key: key, VersionID: versionID}})
	} else {
		err = h.Store.DeleteObject(r.Context(), bucket, key)
	}
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3InvalidObjectKey):
			writeError(w, http.StatusBadRequest, "InvalidRequest", "The specified key is not valid.")
		default:
			h.Logger.Error("s3 DeleteObject failed", "bucket", bucket, "key", key, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete object")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeObjectError(w http.ResponseWriter, h *Handler, bucket, key string, err error) {
	switch {
	case errors.Is(err, state.ErrS3BucketNotFound):
		writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
	case errors.Is(err, state.ErrS3ObjectNotFound):
		writeError(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
	case errors.Is(err, state.ErrS3InvalidObjectKey):
		writeError(w, http.StatusBadRequest, "InvalidRequest", "The specified key is not valid.")
	case errors.Is(err, state.ErrS3RangeReadInconsistent):
		writeError(w, http.StatusPreconditionFailed, "PreconditionFailed", "The object content changed during the read.")
	default:
		h.Logger.Error("s3 object operation failed", "bucket", bucket, "key", key, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to access object")
	}
}

func writeObjectResponse(w http.ResponseWriter, obj state.S3Object, body []byte) {
	writeObjectHeaders(w, obj)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func writeObjectRangeResponse(w http.ResponseWriter, obj state.S3Object, body []byte, start, end int64) {
	writeObjectRangeHeaders(w, obj, start, end)
	w.WriteHeader(http.StatusPartialContent)
	_, _ = w.Write(body)
}

func writeObjectRangeHeaders(w http.ResponseWriter, obj state.S3Object, start, end int64) {
	w.Header().Set("Content-Type", obj.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.Header().Set("Content-Range", contentRangeValue(start, end, obj.Size))
	w.Header().Set("ETag", formatETag(obj.ETag))
	w.Header().Set("Last-Modified", obj.UpdatedAt.UTC().Format(http.TimeFormat))
	if obj.VersionID != "" {
		w.Header().Set("x-amz-version-id", obj.VersionID)
	}
}

func writeObjectHeaders(w http.ResponseWriter, obj state.S3Object) {
	w.Header().Set("Content-Type", obj.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	w.Header().Set("ETag", formatETag(obj.ETag))
	w.Header().Set("Last-Modified", obj.UpdatedAt.UTC().Format(http.TimeFormat))
	if obj.VersionID != "" {
		w.Header().Set("x-amz-version-id", obj.VersionID)
	}
}

func formatETag(hexMD5 string) string {
	return `"` + hexMD5 + `"`
}
