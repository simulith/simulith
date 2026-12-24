package state

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrS3BucketNotFound is returned when bucket metadata is missing.
	ErrS3BucketNotFound = errors.New("s3 bucket not found")
	// ErrS3BucketNotEmpty is returned when DeleteBucket is called on a non-empty bucket.
	ErrS3BucketNotEmpty = errors.New("s3 bucket not empty")
	// ErrS3ObjectNotFound is returned when object metadata or file is missing.
	ErrS3ObjectNotFound = errors.New("s3 object not found")
	// ErrS3InvalidObjectKey is returned when an object key is empty or unsafe.
	ErrS3InvalidObjectKey = errors.New("s3 invalid object key")
	// ErrS3InvalidBucketName is returned when a bucket name is unsafe on disk.
	ErrS3InvalidBucketName = errors.New("s3 invalid bucket name")
	// ErrS3DiskPathCollision is returned when a write targets a path owned by another object key.
	ErrS3DiskPathCollision = errors.New("s3 disk path collision")
	// ErrS3RangeReadInconsistent is returned when object bytes change during a ranged read.
	ErrS3RangeReadInconsistent = errors.New("s3 ranged read inconsistent")
	// ErrS3UploadNotFound is returned when a multipart upload id is unknown.
	ErrS3UploadNotFound = errors.New("s3 multipart upload not found")
	// ErrS3InvalidPartNumber is returned when part number is out of range.
	ErrS3InvalidPartNumber = errors.New("s3 invalid part number")
	// ErrS3InvalidPart is returned when a completed part ETag does not match.
	ErrS3InvalidPart = errors.New("s3 invalid multipart part")
	// ErrS3EncryptionNotFound is returned when bucket encryption is unset.
	ErrS3EncryptionNotFound = errors.New("s3 bucket encryption not configured")
	// ErrS3LifecycleNotFound is returned when bucket lifecycle is unset.
	ErrS3LifecycleNotFound = errors.New("s3 bucket lifecycle not configured")
	// ErrS3TagSetNotFound is returned when bucket tags are unset.
	ErrS3TagSetNotFound = errors.New("s3 bucket tag set not configured")
	// ErrS3CORSNotFound is returned when bucket CORS is unset.
	ErrS3CORSNotFound = errors.New("s3 bucket cors not configured")
)

// S3Bucket is metadata for an object store bucket.
type S3Bucket struct {
	Name      string
	CreatedAt time.Time
}

// S3CompletedPart identifies an uploaded part for CompleteMultipartUpload.
type S3CompletedPart struct {
	PartNumber int
	ETag       string
}

// S3MultipartUpload is in-progress multipart state.
type S3MultipartUpload struct {
	UploadID    string
	Bucket      string
	Key         string
	ContentType string
}

// S3Object is metadata for a stored object.
type S3Object struct {
	Bucket      string
	Key         string
	ContentType string
	ETag        string
	Size        int64
	UpdatedAt   time.Time
	VersionID   string
}

// S3DeleteObject identifies an object (and optional version) for DeleteObjects.
type S3DeleteObject struct {
	Key       string
	VersionID string
}

const S3NullVersionID = "null"

// S3NotificationConfiguration holds bucket event notification targets.
type S3NotificationConfiguration struct {
	LambdaFunctionConfigurations []S3LambdaFunctionConfiguration
	TopicConfigurations          []S3TopicConfiguration
}

// S3TopicConfiguration maps S3 events to an SNS topic ARN.
type S3TopicConfiguration struct {
	ID           string
	TopicArn     string
	Events       []string
	FilterPrefix string
	FilterSuffix string
}

// S3LambdaFunctionConfiguration maps S3 events to a Lambda function ARN.
type S3LambdaFunctionConfiguration struct {
	ID                string
	LambdaFunctionArn string
	Events            []string
	FilterPrefix      string
	FilterSuffix      string
}

// S3PublicAccessBlockConfiguration mirrors PutPublicAccessBlock.
type S3PublicAccessBlockConfiguration struct {
	BlockPublicAcls       bool
	IgnorePublicAcls      bool
	BlockPublicPolicy     bool
	RestrictPublicBuckets bool
}

// S3BucketEncryptionConfiguration mirrors PutBucketEncryption (SSE-S3 / SSE-KMS).
type S3BucketEncryptionConfiguration struct {
	SSEAlgorithm     string
	KMSMasterKeyID   string `json:",omitempty"`
	BucketKeyEnabled bool
}

// S3BucketTag is one key/value on a bucket tag set.
type S3BucketTag struct {
	Key   string
	Value string
}

// S3CORSRule is one PutBucketCors rule.
type S3CORSRule struct {
	ID             string   `json:"id,omitempty"`
	AllowedOrigins []string `json:"allowedOrigins"`
	AllowedMethods []string `json:"allowedMethods"`
	AllowedHeaders []string `json:"allowedHeaders,omitempty"`
	ExposeHeaders  []string `json:"exposeHeaders,omitempty"`
	MaxAgeSeconds  *int     `json:"maxAgeSeconds,omitempty"`
}

// S3Store persists S3 bucket metadata and exposes the on-disk object layout root.
type S3Store interface {
	ListBuckets(ctx context.Context) ([]S3Bucket, error)
	GetBucket(ctx context.Context, name string) (*S3Bucket, error)
	CreateBucket(ctx context.Context, name string) (S3Bucket, error)
	DeleteBucket(ctx context.Context, name string) error
	PutObject(ctx context.Context, bucket, key string, body []byte, contentType string) (S3Object, error)
	GetObject(ctx context.Context, bucket, key string) (S3Object, []byte, error)
	HeadObject(ctx context.Context, bucket, key string) (S3Object, error)
	ReadS3ObjectRange(ctx context.Context, bucket string, obj S3Object, start, end int64) ([]byte, error)
	DeleteObject(ctx context.Context, bucket, key string) error
	CopyObject(ctx context.Context, destBucket, destKey, srcBucket, srcKey string) (S3Object, error)
	DeleteObjects(ctx context.Context, bucket string, objects []S3DeleteObject) ([]S3DeleteObject, error)
	CreateMultipartUpload(ctx context.Context, bucket, key, contentType string) (S3MultipartUpload, error)
	UploadPart(ctx context.Context, uploadID string, partNumber int, body []byte) (string, error)
	CompleteMultipartUpload(ctx context.Context, uploadID string, parts []S3CompletedPart) (S3Object, error)
	AbortMultipartUpload(ctx context.Context, uploadID string) error
	ListObjectsV2(ctx context.Context, bucket, prefix string, maxKeys int, continuationToken string) (S3ListObjectsPage, error)
	ListObjectVersions(ctx context.Context, bucket, prefix string, maxKeys int, keyMarker string) (S3ListObjectsPage, error)
	S3DataDir() string
	EnsureS3Layout(ctx context.Context) error
	ClearS3(ctx context.Context) error
	GetBucketNotificationConfiguration(ctx context.Context, bucket string) (S3NotificationConfiguration, error)
	PutBucketNotificationConfiguration(ctx context.Context, bucket string, cfg S3NotificationConfiguration) error
	GetBucketPolicy(ctx context.Context, bucket string) (string, error)
	PutBucketPolicy(ctx context.Context, bucket, policyJSON string) error
	DeleteBucketPolicy(ctx context.Context, bucket string) error
	GetPublicAccessBlock(ctx context.Context, bucket string) (S3PublicAccessBlockConfiguration, error)
	PutPublicAccessBlock(ctx context.Context, bucket string, cfg S3PublicAccessBlockConfiguration) error
	DeletePublicAccessBlock(ctx context.Context, bucket string) error
	GetBucketVersioning(ctx context.Context, bucket string) (string, error)
	PutBucketVersioning(ctx context.Context, bucket, status string) error
	GetBucketEncryption(ctx context.Context, bucket string) (S3BucketEncryptionConfiguration, error)
	PutBucketEncryption(ctx context.Context, bucket string, cfg S3BucketEncryptionConfiguration) error
	DeleteBucketEncryption(ctx context.Context, bucket string) error
	GetBucketLifecycle(ctx context.Context, bucket string) (string, error)
	PutBucketLifecycle(ctx context.Context, bucket, xmlBody string) error
	DeleteBucketLifecycle(ctx context.Context, bucket string) error
	GetBucketTagging(ctx context.Context, bucket string) ([]S3BucketTag, error)
	PutBucketTagging(ctx context.Context, bucket string, tags []S3BucketTag) error
	DeleteBucketTagging(ctx context.Context, bucket string) error
	GetBucketCORS(ctx context.Context, bucket string) ([]S3CORSRule, error)
	PutBucketCORS(ctx context.Context, bucket string, rules []S3CORSRule) error
	DeleteBucketCORS(ctx context.Context, bucket string) error
}
