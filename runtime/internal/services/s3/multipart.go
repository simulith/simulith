package s3

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) createMultipartUpload(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}

	contentType := r.Header.Get("Content-Type")
	upload, err := h.Store.CreateMultipartUpload(r.Context(), bucket, key, contentType)
	if err != nil {
		writeMultipartStoreError(w, h, err)
		return
	}

	type result struct {
		XMLName  xml.Name `xml:"InitiateMultipartUploadResult"`
		Xmlns    string   `xml:"xmlns,attr"`
		Bucket   string   `xml:"Bucket"`
		Key      string   `xml:"Key"`
		UploadID string   `xml:"UploadId"`
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	_ = xml.NewEncoder(w).Encode(result{
		Xmlns:    xmlNamespace,
		Bucket:   upload.Bucket,
		Key:      upload.Key,
		UploadID: upload.UploadID,
	})
}

func (h *Handler) uploadPart(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}
	_ = bucket
	_ = key

	uploadID := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	partNumber, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("partNumber")))
	if err != nil || uploadID == "" {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid part upload request.")
		return
	}

	body, err := readDecodedObjectBody(r)
	if err != nil {
		if errors.Is(err, ErrMalformedAWSChunked) {
			writeError(w, http.StatusBadRequest, "InvalidRequest", "malformed aws-chunked request body")
			return
		}
		h.Logger.Error("s3 UploadPart read body failed", "uploadId", uploadID, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to read part body")
		return
	}

	etag, err := h.Store.UploadPart(r.Context(), uploadID, partNumber, body)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3UploadNotFound):
			writeError(w, http.StatusNotFound, "NoSuchUpload", "The specified multipart upload does not exist.")
		case errors.Is(err, state.ErrS3InvalidPartNumber):
			writeError(w, http.StatusBadRequest, "InvalidPartNumber", "Part number must be an integer between 1 and 10000, inclusive.")
		default:
			h.Logger.Error("s3 UploadPart failed", "uploadId", uploadID, "partNumber", partNumber, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to upload part")
		}
		return
	}

	quoted := formatETag(etag)
	w.Header().Set("ETag", quoted)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) completeMultipartUpload(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}
	_ = bucket
	_ = key

	uploadID := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	if uploadID == "" {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Missing uploadId.")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.Logger.Error("s3 CompleteMultipartUpload read body failed", "uploadId", uploadID, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to read request body")
		return
	}

	type completeRequest struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Parts   []struct {
			PartNumber int    `xml:"PartNumber"`
			ETag       string `xml:"ETag"`
		} `xml:"Part"`
	}
	var req completeRequest
	if len(body) > 0 {
		if err := xml.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
			return
		}
	}

	parts := make([]state.S3CompletedPart, 0, len(req.Parts))
	for _, p := range req.Parts {
		parts = append(parts, state.S3CompletedPart{
			PartNumber: p.PartNumber,
			ETag:       p.ETag,
		})
	}

	obj, err := h.Store.CompleteMultipartUpload(r.Context(), uploadID, parts)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3UploadNotFound):
			writeError(w, http.StatusNotFound, "NoSuchUpload", "The specified multipart upload does not exist.")
		case errors.Is(err, state.ErrS3InvalidPart), errors.Is(err, state.ErrS3InvalidPartNumber):
			writeError(w, http.StatusBadRequest, "InvalidPart", "One or more of the specified parts could not be found or the ETag did not match.")
		default:
			h.Logger.Error("s3 CompleteMultipartUpload failed", "uploadId", uploadID, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to complete multipart upload")
		}
		return
	}

	type completeResult struct {
		XMLName  xml.Name `xml:"CompleteMultipartUploadResult"`
		Xmlns    string   `xml:"xmlns,attr"`
		Location string   `xml:"Location"`
		Bucket   string   `xml:"Bucket"`
		Key      string   `xml:"Key"`
		ETag     string   `xml:"ETag"`
	}

	etag := formatETag(obj.ETag)
	h.dispatchObjectCreatedNotifications(r.Context(), obj.Bucket, obj.Key, obj, "ObjectCreated:CompleteMultipartUpload")
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	_ = xml.NewEncoder(w).Encode(completeResult{
		Xmlns:    xmlNamespace,
		Location: "/" + obj.Bucket + "/" + obj.Key,
		Bucket:   obj.Bucket,
		Key:      obj.Key,
		ETag:     etag,
	})
}

func (h *Handler) abortMultipartUpload(w http.ResponseWriter, r *http.Request) {
	bucket, key, ok := objectFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Invalid object path.")
		return
	}
	_ = bucket
	_ = key

	uploadID := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	if uploadID == "" {
		writeError(w, http.StatusBadRequest, "InvalidRequest", "Missing uploadId.")
		return
	}

	if err := h.Store.AbortMultipartUpload(r.Context(), uploadID); err != nil {
		switch {
		case errors.Is(err, state.ErrS3UploadNotFound):
			// Completed or unknown upload id: AWS returns NoSuchUpload; tolerate for SDK teardown after CompleteMultipartUpload.
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			h.Logger.Error("s3 AbortMultipartUpload failed", "uploadId", uploadID, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to abort multipart upload")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeMultipartStoreError(w http.ResponseWriter, h *Handler, err error) {
	switch {
	case errors.Is(err, state.ErrS3BucketNotFound):
		writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
	case errors.Is(err, state.ErrS3InvalidObjectKey):
		writeError(w, http.StatusBadRequest, "InvalidRequest", "The specified key is not valid.")
	default:
		h.Logger.Error("s3 multipart store error", "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "multipart operation failed")
	}
}
