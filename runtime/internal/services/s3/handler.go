package s3

import (
	"context"
	"encoding/xml"
	"errors"
	"log/slog"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Handler serves S3 REST API requests on the runtime HTTP port.
type Handler struct {
	Store     state.S3Store
	Region    string
	AccountID string
	OwnerID   string
	SigV4     *sigv4.Verifier
	Logger    *slog.Logger
	Lambda    LambdaInvoker
	SNS       SNSNotifier
}

// NewHandler builds an S3 REST handler.
func NewHandler(logger *slog.Logger, auth config.Auth, store state.S3Store) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	accountID := defaultAccountID
	sigv4Cfg := sigv4.Config{
		ValidateSignatures: auth.ValidateSignatures,
		AccessKeyID:        auth.AccessKeyID,
		SecretAccessKey:    auth.SecretAccessKey,
		Region:             auth.Region,
	}
	region := auth.Region
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{
		Store:     store,
		Region:    region,
		AccountID: accountID,
		OwnerID:   defaultOwnerID,
		SigV4:     sigv4.NewVerifier(sigv4Cfg),
		Logger:    logger,
	}
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h.SigV4.Verify(r, nil, serviceName); err != nil {
		writeError(w, http.StatusForbidden, "SignatureDoesNotMatch", err.Error())
		return
	}

	switch {
	case isListBucketsRequest(r):
		h.listBuckets(w, r)
	case isHeadBucketRequest(r):
		// HEAD /{bucket} — used by the Terraform provider to confirm the bucket exists.
		h.headBucket(w, r)
	case isBucketSubResourceRequest(r):
		// Bucket-level configuration reads (versioning, location, acl, etc.) — must
		// be checked before generic GET/DELETE dispatchers that also look at bucket paths.
		h.bucketSubResourceGet(w, r)
	case isPutBucketNotificationRequest(r):
		h.putBucketNotificationConfiguration(w, r)
	case isPutBucketPolicyRequest(r):
		h.putBucketPolicy(w, r)
	case isPutPublicAccessBlockRequest(r):
		h.putPublicAccessBlock(w, r)
	case isPutBucketVersioningRequest(r):
		h.putBucketVersioning(w, r)
	case isPutBucketEncryptionRequest(r):
		h.putBucketEncryption(w, r)
	case isPutBucketLifecycleRequest(r):
		h.putBucketLifecycle(w, r)
	case isPutBucketTaggingRequest(r):
		h.putBucketTagging(w, r)
	case isPutBucketCorsRequest(r):
		h.putBucketCors(w, r)
	case isDeleteBucketEncryptionRequest(r):
		h.deleteBucketEncryption(w, r)
	case isDeleteBucketLifecycleRequest(r):
		h.deleteBucketLifecycle(w, r)
	case isDeleteBucketPolicyRequest(r):
		h.deleteBucketPolicy(w, r)
	case isDeleteBucketTaggingRequest(r):
		h.deleteBucketTagging(w, r)
	case isDeleteBucketCorsRequest(r):
		h.deleteBucketCors(w, r)
	case isDeletePublicAccessBlockRequest(r):
		h.deletePublicAccessBlock(w, r)
	case isCreateBucketRequest(r):
		h.createBucket(w, r)
	case isDeleteBucketRequest(r):
		h.deleteBucket(w, r)
	case isDeleteObjectsRequest(r):
		h.deleteObjects(w, r)
	case isCreateMultipartUploadRequest(r):
		h.createMultipartUpload(w, r)
	case isCompleteMultipartUploadRequest(r):
		h.completeMultipartUpload(w, r)
	case isUploadPartRequest(r):
		h.uploadPart(w, r)
	case isCopyObjectRequest(r):
		h.copyObject(w, r)
	case isPutObjectRequest(r):
		h.putObject(w, r)
	case isGetObjectTaggingRequest(r):
		h.getObjectTagging(w, r)
	case isGetObjectRequest(r):
		h.getObject(w, r)
	case isHeadObjectRequest(r):
		h.headObject(w, r)
	case isDeleteObjectRequest(r):
		h.deleteObject(w, r)
	case isAbortMultipartUploadRequest(r):
		h.abortMultipartUpload(w, r)
	case isListObjectVersionsRequest(r):
		h.listObjectVersions(w, r)
	case isListObjectsV2Request(r):
		h.listObjectsV2(w, r)
	case isListObjectsRequest(r):
		h.listObjects(w, r)
	default:
		writeError(w, http.StatusNotImplemented, "NotImplemented", "S3 operation not implemented")
	}
}

func (h *Handler) listBuckets(w http.ResponseWriter, r *http.Request) {
	buckets, err := h.Store.ListBuckets(r.Context())
	if err != nil {
		h.Logger.Error("s3 ListBuckets failed", "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to list buckets")
		return
	}

	type bucketEntry struct {
		Name         string `xml:"Name"`
		CreationDate string `xml:"CreationDate"`
	}
	type owner struct {
		ID          string `xml:"ID"`
		DisplayName string `xml:"DisplayName"`
	}
	type result struct {
		XMLName xml.Name `xml:"ListAllMyBucketsResult"`
		Owner   owner    `xml:"Owner"`
		Buckets struct {
			Bucket []bucketEntry `xml:"Bucket"`
		} `xml:"Buckets"`
	}

	payload := result{}
	payload.Owner = owner{ID: h.OwnerID, DisplayName: defaultDisplayName}
	for _, b := range buckets {
		payload.Buckets.Bucket = append(payload.Buckets.Bucket, bucketEntry{
			Name:         b.Name,
			CreationDate: b.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
		})
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	_ = enc.Encode(payload)
}

func (h *Handler) createBucket(w http.ResponseWriter, r *http.Request) {
	name, ok := bucketFromRequest(r)
	if !ok || !validBucketName(name) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	bucket, err := h.Store.CreateBucket(r.Context(), name)
	if err != nil {
		h.Logger.Error("s3 CreateBucket failed", "bucket", name, "error", err)
		writeError(w, http.StatusInternalServerError, "InternalError", "failed to create bucket")
		return
	}

	w.Header().Set("Location", "/"+bucket.Name)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) deleteBucket(w http.ResponseWriter, r *http.Request) {
	name, ok := bucketFromRequest(r)
	if !ok || !validBucketName(name) {
		writeError(w, http.StatusBadRequest, "InvalidBucketName", "The specified bucket is not valid.")
		return
	}

	err := h.Store.DeleteBucket(r.Context(), name)
	if err != nil {
		switch {
		case errors.Is(err, state.ErrS3BucketNotFound):
			writeError(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist.")
		case errors.Is(err, state.ErrS3BucketNotEmpty):
			writeError(w, http.StatusConflict, "BucketNotEmpty", "The bucket you tried to delete is not empty.")
		default:
			h.Logger.Error("s3 DeleteBucket failed", "bucket", name, "error", err)
			writeError(w, http.StatusInternalServerError, "InternalError", "failed to delete bucket")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// EnsureLayout prepares on-disk storage for S3 objects.
func (h *Handler) EnsureLayout(ctx context.Context) error {
	if h.Store == nil {
		return nil
	}
	return h.Store.EnsureS3Layout(ctx)
}
