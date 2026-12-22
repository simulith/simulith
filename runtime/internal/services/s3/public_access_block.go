package s3

import (
	"encoding/xml"
	"errors"
	"io"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) putPublicAccessBlock(w http.ResponseWriter, r *http.Request) {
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

	cfg, err := parsePublicAccessBlockXML(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "MalformedXML", "The XML you provided was not well-formed or did not validate against our published schema.")
		return
	}

	if err := h.Store.PutPublicAccessBlock(r.Context(), bucket, cfg); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to put public access block")
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) getPublicAccessBlock(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	cfg, err := h.Store.GetPublicAccessBlock(r.Context(), bucket)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3PublicAccessBlockNotFound):
			writeError(w, http.StatusNotFound, "NoSuchPublicAccessBlockConfiguration", "The public access block configuration was not found")
		default:
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to get public access block")
		}
		return
	}

	writeXML(w, http.StatusOK, publicAccessBlockToXML(cfg))
}

func (h *Handler) deletePublicAccessBlock(w http.ResponseWriter, r *http.Request) {
	bucket, ok := bucketFromRequest(r)
	if !ok || !validBucketName(bucket) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	if err := h.Store.DeletePublicAccessBlock(r.Context(), bucket); err != nil {
		if errors.Is(err, state.ErrS3BucketNotFound) {
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete public access block")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parsePublicAccessBlockXML(body []byte) (state.S3PublicAccessBlockConfiguration, error) {
	type publicAccessBlockConfiguration struct {
		XMLName               xml.Name `xml:"PublicAccessBlockConfiguration"`
		BlockPublicAcls       bool     `xml:"BlockPublicAcls"`
		IgnorePublicAcls      bool     `xml:"IgnorePublicAcls"`
		BlockPublicPolicy     bool     `xml:"BlockPublicPolicy"`
		RestrictPublicBuckets bool     `xml:"RestrictPublicBuckets"`
	}
	var doc publicAccessBlockConfiguration
	if err := xml.Unmarshal(body, &doc); err != nil {
		return state.S3PublicAccessBlockConfiguration{}, err
	}
	return state.S3PublicAccessBlockConfiguration{
		BlockPublicAcls:       doc.BlockPublicAcls,
		IgnorePublicAcls:      doc.IgnorePublicAcls,
		BlockPublicPolicy:     doc.BlockPublicPolicy,
		RestrictPublicBuckets: doc.RestrictPublicBuckets,
	}, nil
}

func publicAccessBlockToXML(cfg state.S3PublicAccessBlockConfiguration) any {
	type publicAccessBlockConfiguration struct {
		XMLName               xml.Name `xml:"PublicAccessBlockConfiguration"`
		Xmlns                 string   `xml:"xmlns,attr"`
		BlockPublicAcls       bool     `xml:"BlockPublicAcls"`
		IgnorePublicAcls      bool     `xml:"IgnorePublicAcls"`
		BlockPublicPolicy     bool     `xml:"BlockPublicPolicy"`
		RestrictPublicBuckets bool     `xml:"RestrictPublicBuckets"`
	}
	return publicAccessBlockConfiguration{
		Xmlns:                 xmlNamespace,
		BlockPublicAcls:       cfg.BlockPublicAcls,
		IgnorePublicAcls:      cfg.IgnorePublicAcls,
		BlockPublicPolicy:     cfg.BlockPublicPolicy,
		RestrictPublicBuckets: cfg.RestrictPublicBuckets,
	}
}
