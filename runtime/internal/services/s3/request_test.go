package s3

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBucketFromVirtualHost(t *testing.T) {
	t.Parallel()

	cases := []struct {
		host   string
		bucket string
		ok     bool
	}{
		{host: "demo-bucket.s3.us-east-1.amazonaws.com", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.s3.amazonaws.com", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.localhost", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.localhost:4566", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.127.0.0.1.sslip.io", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.127.0.0.1.sslip.io:4566", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.127.0.0.1.nip.io", bucket: "demo-bucket", ok: true},
		{host: "demo-bucket.127-0-0-1.sslip.io", bucket: "demo-bucket", ok: true},
		{host: "localhost", ok: false},
		{host: "127.0.0.1", ok: false},
		{host: "127.0.0.1:4566", ok: false},
		{host: "127.0.0.1.sslip.io", ok: false},
		{host: "s3.amazonaws.com", ok: false},
	}

	for _, tc := range cases {
		t.Run(tc.host, func(t *testing.T) {
			t.Parallel()
			got, ok := bucketFromVirtualHost(tc.host)
			if ok != tc.ok || got != tc.bucket {
				t.Fatalf("bucketFromVirtualHost(%q) = (%q, %v), want (%q, %v)", tc.host, got, ok, tc.bucket, tc.ok)
			}
		})
	}
}

func TestIsS3Request_localVirtualHost(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "http://demo-bucket.localhost/demo-network-state", nil)
	if !IsS3Request(req) {
		t.Fatal("expected S3 request for virtual-hosted localhost object")
	}
}

func TestIsHeadBucketRequest_notVirtualHostedObject(t *testing.T) {
	t.Parallel()
	headObj := httptest.NewRequest(http.MethodHead, "http://demo-bucket.localhost/demo-network-state", nil)
	if isHeadBucketRequest(headObj) {
		t.Fatal("HEAD /{key} on virtual host must be HeadObject, not HeadBucket")
	}
	if !isHeadObjectRequest(headObj) {
		t.Fatal("expected HeadObject for virtual-hosted HEAD /{key}")
	}

	headBucket := httptest.NewRequest(http.MethodHead, "http://127.0.0.1:4566/demo-bucket", nil)
	if !isHeadBucketRequest(headBucket) {
		t.Fatal("expected HeadBucket for path-style HEAD /{bucket}")
	}
}
