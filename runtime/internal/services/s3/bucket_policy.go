package s3

import (
	"errors"
	"io"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) putBucketPolicy(w http.ResponseWriter, r *http.Request) {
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
	if len(body) == 0 {
		writeError(w, http.StatusBadRequest, "MalformedPolicy", "Policy is required.")
		return
	}

	if err := h.Store.PutBucketPolicy(r.Context(), bucket, string(body)); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put bucket policy")
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) getBucketPolicy(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	policy, err := h.Store.GetBucketPolicy(r.Context(), bucket)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3BucketPolicyNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucketPolicy", "The bucket policy does not exist")
		default:
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to get bucket policy")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(policy))
}

func (h *Handler) deleteBucketPolicy(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	if err := h.Store.DeleteBucketPolicy(r.Context(), bucket); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete bucket policy")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
