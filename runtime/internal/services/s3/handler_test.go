package s3

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
	verifys3 "github.com/simulith/simulith/runtime/internal/verify/s3"
)

func openTestStore(t *testing.T) *state.SQLiteStore {
	t.Helper()
	store, err := state.OpenSQLite(config.State{
		Driver: "sqlite",
		Path:   filepath.Join(t.TempDir(), "state.db"),
	})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestIsS3Request_listBucketsQuery(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "/?x-id=ListBuckets", nil)
	if !IsS3Request(req) {
		t.Fatal("expected S3 request for ListBuckets query")
	}
}

func TestHandler_listBuckets_empty(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	req := httptest.NewRequest(http.MethodGet, "/?x-id=ListBuckets", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/xml") {
		t.Fatalf("content-type = %q", ct)
	}

	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), "ListAllMyBucketsResult") {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestHandler_Handles_routesListBuckets(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)
	if !h.Handles(httptest.NewRequest(http.MethodGet, "/?x-id=ListBuckets", nil)) {
		t.Fatal("Handles should be true for ListBuckets")
	}
}

func TestHandler_listBuckets_xmlDecode(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	req := httptest.NewRequest(http.MethodGet, "/?x-id=ListBuckets", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	type result struct {
		XMLName xml.Name `xml:"ListAllMyBucketsResult"`
		Owner   struct {
			DisplayName string `xml:"DisplayName"`
		} `xml:"Owner"`
		Buckets struct {
			Bucket []struct {
				Name string `xml:"Name"`
			} `xml:"Bucket"`
		} `xml:"Buckets"`
	}
	var payload result
	if err := xml.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode xml: %v", err)
	}
	if payload.Owner.DisplayName != defaultDisplayName {
		t.Fatalf("owner display name = %q", payload.Owner.DisplayName)
	}
	if len(payload.Buckets.Bucket) != 0 {
		t.Fatalf("expected empty buckets, got %d", len(payload.Buckets.Bucket))
	}
}

func TestHandler_createBucket_trailingSlash(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	// AWS SDK v3 path-style CreateBucket sends PUT /{bucket}/ with a trailing slash.
	createReq := httptest.NewRequest(http.MethodPut, "/my-bucket/", nil)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
}

func TestHandler_virtualHostedCreateAndGetBucketPolicy(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{ValidateSignatures: false, Region: "us-east-1"}, store)
	if err := h.EnsureLayout(t.Context()); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}

	createReq := httptest.NewRequest(http.MethodPut, "/", nil)
	createReq.Host = "vh-policy-bucket.localhost"
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("virtual-hosted CreateBucket status = %d body=%s", createRec.Code, createRec.Body.String())
	}

	getMissing := httptest.NewRequest(http.MethodGet, "/?policy", nil)
	getMissing.Host = "vh-policy-bucket.localhost"
	getMissingRec := httptest.NewRecorder()
	h.ServeHTTP(getMissingRec, getMissing)
	if getMissingRec.Code != http.StatusNotFound {
		t.Fatalf("GetBucketPolicy missing status=%d body=%s", getMissingRec.Code, getMissingRec.Body.String())
	}
	if strings.Contains(getMissingRec.Body.String(), "ListAllMyBucketsResult") {
		t.Fatalf("GetBucketPolicy routed to ListBuckets: %s", getMissingRec.Body.String())
	}

	policy := `{"Version":"2012-10-17","Statement":[]}`
	putPolicy := httptest.NewRequest(http.MethodPut, "/?policy", strings.NewReader(policy))
	putPolicy.Host = "vh-policy-bucket.localhost"
	putPolicyRec := httptest.NewRecorder()
	h.ServeHTTP(putPolicyRec, putPolicy)
	if putPolicyRec.Code != http.StatusOK {
		t.Fatalf("PutBucketPolicy status=%d body=%s", putPolicyRec.Code, putPolicyRec.Body.String())
	}

	getPolicy := httptest.NewRequest(http.MethodGet, "/?policy", nil)
	getPolicy.Host = "vh-policy-bucket.localhost"
	getPolicyRec := httptest.NewRecorder()
	h.ServeHTTP(getPolicyRec, getPolicy)
	if getPolicyRec.Code != http.StatusOK {
		t.Fatalf("GetBucketPolicy status=%d body=%s", getPolicyRec.Code, getPolicyRec.Body.String())
	}
	if strings.TrimSpace(getPolicyRec.Body.String()) != policy {
		t.Fatalf("policy body=%q want=%q", getPolicyRec.Body.String(), policy)
	}
}

func TestHandler_createListDeleteBucket(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createReq := httptest.NewRequest(http.MethodPut, "/my-bucket", nil)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
	if loc := createRec.Header().Get("Location"); loc != "/my-bucket" {
		t.Fatalf("Location = %q", loc)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/?x-id=ListBuckets", nil)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListBuckets status = %d", listRec.Code)
	}
	if !strings.Contains(listRec.Body.String(), "<Name>my-bucket</Name>") {
		t.Fatalf("list body = %s", listRec.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/my-bucket", nil)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DeleteBucket status = %d, body=%s", delRec.Code, delRec.Body.String())
	}

	listRec2 := httptest.NewRecorder()
	h.ServeHTTP(listRec2, listReq)
	if strings.Contains(listRec2.Body.String(), "<Name>my-bucket</Name>") {
		t.Fatalf("bucket still listed after delete: %s", listRec2.Body.String())
	}
}

func TestHandler_createBucket_invalidName(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	req := httptest.NewRequest(http.MethodPut, "/ab", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "InvalidBucketName") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestHandler_deleteBucket_notFound(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	req := httptest.NewRequest(http.MethodDelete, "/no-such-bucket", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_getObject_virtualHostLocalhost(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createReq := httptest.NewRequest(http.MethodPut, "/vh-bucket", nil)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	putReq := httptest.NewRequest(http.MethodPut, "/vh-bucket/state.tfstate", strings.NewReader(`{"version":4}`))
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutObject status = %d, body=%s", putRec.Code, putRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "http://vh-bucket.localhost/state.tfstate", nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("virtual-hosted GetObject status = %d, body=%s", getRec.Code, getRec.Body.String())
	}
	if body := getRec.Body.String(); body != `{"version":4}` {
		t.Fatalf("virtual-hosted GetObject body = %q", body)
	}

	headReq := httptest.NewRequest(http.MethodHead, "http://vh-bucket.localhost/state.tfstate", nil)
	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("virtual-hosted HeadObject status = %d, body=%s", headRec.Code, headRec.Body.String())
	}
	if cl := headRec.Header().Get("Content-Length"); cl != "13" {
		t.Fatalf("virtual-hosted HeadObject Content-Length = %q, want 13", cl)
	}

	sslipReq := httptest.NewRequest(http.MethodGet, "http://vh-bucket.127.0.0.1.sslip.io:4566/state.tfstate", nil)
	sslipRec := httptest.NewRecorder()
	h.ServeHTTP(sslipRec, sslipReq)
	if sslipRec.Code != http.StatusOK {
		t.Fatalf("sslip.io GetObject status = %d, body=%s", sslipRec.Code, sslipRec.Body.String())
	}

	nestedPutReq := httptest.NewRequest(http.MethodPut, "/vh-bucket/assets/app.js", strings.NewReader("console.log('ok')"))
	nestedPutReq.Header.Set("Content-Type", "application/javascript")
	nestedPutRec := httptest.NewRecorder()
	h.ServeHTTP(nestedPutRec, nestedPutReq)
	if nestedPutRec.Code != http.StatusOK {
		t.Fatalf("PutObject nested status = %d, body=%s", nestedPutRec.Code, nestedPutRec.Body.String())
	}

	nestedGetReq := httptest.NewRequest(http.MethodGet, "http://vh-bucket.127.0.0.1.sslip.io:4566/assets/app.js", nil)
	nestedGetRec := httptest.NewRecorder()
	h.ServeHTTP(nestedGetRec, nestedGetReq)
	if nestedGetRec.Code != http.StatusOK {
		t.Fatalf("virtual-hosted nested GetObject status = %d, body=%s", nestedGetRec.Code, nestedGetRec.Body.String())
	}
	if nestedGetRec.Body.String() != "console.log('ok')" {
		t.Fatalf("virtual-hosted nested GetObject body = %q", nestedGetRec.Body.String())
	}
}

func TestHandler_putGetHeadDeleteObject(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createReq := httptest.NewRequest(http.MethodPut, "/obj-bucket", nil)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	putReq := httptest.NewRequest(http.MethodPut, "/obj-bucket/readme.txt", strings.NewReader("hello s3"))
	putReq.Header.Set("Content-Type", "text/plain")
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutObject status = %d, body=%s", putRec.Code, putRec.Body.String())
	}
	etag := putRec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header on PutObject")
	}

	headReq := httptest.NewRequest(http.MethodHead, "/obj-bucket/readme.txt", nil)
	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("HeadObject status = %d", headRec.Code)
	}
	if headRec.Header().Get("ETag") != etag {
		t.Fatalf("Head ETag = %q, want %q", headRec.Header().Get("ETag"), etag)
	}
	if headRec.Header().Get("Content-Type") != "text/plain" {
		t.Fatalf("Head Content-Type = %q", headRec.Header().Get("Content-Type"))
	}

	getReq := httptest.NewRequest(http.MethodGet, "/obj-bucket/readme.txt", nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetObject status = %d, body=%s", getRec.Code, getRec.Body.String())
	}
	if got := getRec.Body.String(); got != "hello s3" {
		t.Fatalf("GetObject body = %q", got)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/obj-bucket/readme.txt", nil)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DeleteObject status = %d", delRec.Code)
	}

	getRec2 := httptest.NewRecorder()
	h.ServeHTTP(getRec2, getReq)
	if getRec2.Code != http.StatusNotFound {
		t.Fatalf("GetObject after delete status = %d", getRec2.Code)
	}
}

func TestHandler_putObject_noSuchBucket(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	req := httptest.NewRequest(http.MethodPut, "/missing/key", strings.NewReader("x"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandler_listObjectsV2(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/list-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	for _, key := range []string{"a/one.txt", "b/two.txt"} {
		putReq := httptest.NewRequest(http.MethodPut, "/list-bucket/"+key, strings.NewReader("x"))
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusOK {
			t.Fatalf("PutObject %s status = %d", key, putRec.Code)
		}
	}

	listReq := httptest.NewRequest(http.MethodGet, "/list-bucket?list-type=2&prefix=a/", nil)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListObjectsV2 status = %d, body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "<Key>a/one.txt</Key>") {
		t.Fatalf("body = %s", listRec.Body.String())
	}
	if strings.Contains(listRec.Body.String(), "<Key>b/two.txt</Key>") {
		t.Fatalf("unexpected key b/two.txt in prefix a/: %s", listRec.Body.String())
	}
}

func TestHandler_listObjectsV1Marker(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/list-v1", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}
	for _, key := range []string{"a.txt", "b.txt"} {
		putReq := httptest.NewRequest(http.MethodPut, "/list-v1/"+key, strings.NewReader("x"))
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusOK {
			t.Fatalf("PutObject %s status = %d", key, putRec.Code)
		}
	}

	firstReq := httptest.NewRequest(http.MethodGet, "/list-v1?max-keys=1", nil)
	firstRec := httptest.NewRecorder()
	h.ServeHTTP(firstRec, firstReq)
	if firstRec.Code != http.StatusOK {
		t.Fatalf("ListObjects status = %d body=%s", firstRec.Code, firstRec.Body.String())
	}
	firstBody := firstRec.Body.String()
	if !strings.Contains(firstBody, "<Key>a.txt</Key>") || !strings.Contains(firstBody, "<IsTruncated>true</IsTruncated>") || !strings.Contains(firstBody, "<NextMarker>a.txt</NextMarker>") {
		t.Fatalf("first page = %s", firstBody)
	}

	secondReq := httptest.NewRequest(http.MethodGet, "/list-v1?max-keys=1&marker=a.txt", nil)
	secondRec := httptest.NewRecorder()
	h.ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusOK {
		t.Fatalf("ListObjects page 2 status = %d body=%s", secondRec.Code, secondRec.Body.String())
	}
	secondBody := secondRec.Body.String()
	if !strings.Contains(secondBody, "<Key>b.txt</Key>") || strings.Contains(secondBody, "<Key>a.txt</Key>") {
		t.Fatalf("second page = %s", secondBody)
	}
}

func TestHandler_copyObject(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/copy-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/copy-bucket/original.txt", strings.NewReader("payload")))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutObject status = %d", putRec.Code)
	}

	copyReq := httptest.NewRequest(http.MethodPut, "/copy-bucket/copied.txt", nil)
	copyReq.Header.Set("x-amz-copy-source", "/copy-bucket/original.txt")
	copyRec := httptest.NewRecorder()
	h.ServeHTTP(copyRec, copyReq)
	if copyRec.Code != http.StatusOK {
		t.Fatalf("CopyObject status = %d, body=%s", copyRec.Code, copyRec.Body.String())
	}
	if !strings.Contains(copyRec.Body.String(), "CopyObjectResult") {
		t.Fatalf("body = %s", copyRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/copy-bucket/copied.txt", nil))
	if getRec.Code != http.StatusOK || getRec.Body.String() != "payload" {
		t.Fatalf("GetObject copied status=%d body=%q", getRec.Code, getRec.Body.String())
	}
}

func TestHandler_deleteObjects(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/batch-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	for _, key := range []string{"one.txt", "two.txt", "three.txt"} {
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/batch-bucket/"+key, strings.NewReader("x")))
		if putRec.Code != http.StatusOK {
			t.Fatalf("PutObject %s status = %d", key, putRec.Code)
		}
	}

	deleteBody := `<?xml version="1.0" encoding="UTF-8"?>
<Delete xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Object><Key>one.txt</Key></Object>
  <Object><Key>two.txt</Key></Object>
</Delete>`
	delReq := httptest.NewRequest(http.MethodPost, "/batch-bucket?delete", strings.NewReader(deleteBody))
	delReq.Header.Set("Content-Type", "application/xml")
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteObjects status = %d, body=%s", delRec.Code, delRec.Body.String())
	}
	if !strings.Contains(delRec.Body.String(), "<Key>one.txt</Key>") || !strings.Contains(delRec.Body.String(), "<Key>two.txt</Key>") {
		t.Fatalf("body = %s", delRec.Body.String())
	}

	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, "/batch-bucket/three.txt", nil))
	if headRec.Code != http.StatusOK {
		t.Fatalf("three.txt should exist, status=%d", headRec.Code)
	}
}

func TestIsS3Request_objectPaths(t *testing.T) {
	t.Parallel()
	cases := []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodPut, "/bucket/key", true},
		{http.MethodGet, "/bucket/key", true},
		{http.MethodHead, "/bucket/prefix/key", true},
		{http.MethodDelete, "/bucket/key", true},
		{http.MethodGet, "/bucket", false},
		{http.MethodGet, "/bucket?notification", true},
		{http.MethodGet, "/bucket?list-type=2", true},
		{http.MethodGet, "/bucket?versions", true},
		{http.MethodGet, "/2015-03-31/event-source-mappings", false},
		{http.MethodGet, "/2015-03-31/functions", false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if got := IsS3Request(req); got != tc.want {
			t.Fatalf("%s %s: IsS3Request = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestHandler_multipartUpload(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/mp-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	initRec := httptest.NewRecorder()
	h.ServeHTTP(initRec, httptest.NewRequest(http.MethodPost, "/mp-bucket/large.bin?uploads", nil))
	if initRec.Code != http.StatusOK {
		t.Fatalf("CreateMultipartUpload status = %d, body=%s", initRec.Code, initRec.Body.String())
	}
	if !strings.Contains(initRec.Body.String(), "UploadId") {
		t.Fatalf("body = %s", initRec.Body.String())
	}
	uploadID := extractXMLTag(initRec.Body.String(), "UploadId")
	if uploadID == "" {
		t.Fatal("missing UploadId")
	}

	part1Rec := httptest.NewRecorder()
	h.ServeHTTP(part1Rec, httptest.NewRequest(http.MethodPut, "/mp-bucket/large.bin?partNumber=1&uploadId="+uploadID, strings.NewReader("aa")))
	if part1Rec.Code != http.StatusOK {
		t.Fatalf("UploadPart 1 status = %d", part1Rec.Code)
	}
	etag1 := strings.Trim(part1Rec.Header().Get("ETag"), `"`)

	part2Rec := httptest.NewRecorder()
	h.ServeHTTP(part2Rec, httptest.NewRequest(http.MethodPut, "/mp-bucket/large.bin?partNumber=2&uploadId="+uploadID, strings.NewReader("bb")))
	if part2Rec.Code != http.StatusOK {
		t.Fatalf("UploadPart 2 status = %d", part2Rec.Code)
	}
	etag2 := part2Rec.Header().Get("ETag")

	completeBody := `<?xml version="1.0" encoding="UTF-8"?>
<CompleteMultipartUpload xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Part><PartNumber>1</PartNumber><ETag>"` + etag1 + `"</ETag></Part>
  <Part><PartNumber>2</PartNumber><ETag>` + etag2 + `</ETag></Part>
</CompleteMultipartUpload>`
	completeReq := httptest.NewRequest(http.MethodPost, "/mp-bucket/large.bin?uploadId="+uploadID, strings.NewReader(completeBody))
	completeReq.Header.Set("Content-Type", "application/xml")
	completeRec := httptest.NewRecorder()
	h.ServeHTTP(completeRec, completeReq)
	if completeRec.Code != http.StatusOK {
		t.Fatalf("CompleteMultipartUpload status = %d, body=%s", completeRec.Code, completeRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/mp-bucket/large.bin", nil))
	if getRec.Code != http.StatusOK || getRec.Body.String() != "aabb" {
		t.Fatalf("GetObject status=%d body=%q", getRec.Code, getRec.Body.String())
	}
}

func extractXMLTag(body, tag string) string {
	start := strings.Index(body, "<"+tag+">")
	if start < 0 {
		return ""
	}
	start += len(tag) + 2
	end := strings.Index(body[start:], "</"+tag+">")
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}

func TestHandler_bucketNotification_putGet(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/evt-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	putBody := `<?xml version="1.0" encoding="UTF-8"?>
<NotificationConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <LambdaFunctionConfiguration>
    <Id>cfg1</Id>
    <LambdaFunctionArn>arn:aws:lambda:us-east-1:000000000000:function:demo-fn</LambdaFunctionArn>
    <Event>s3:ObjectCreated:*</Event>
    <Filter>
      <S3Key>
        <FilterRule><Name>prefix</Name><Value>in/</Value></FilterRule>
      </S3Key>
    </Filter>
  </LambdaFunctionConfiguration>
</NotificationConfiguration>`
	putReq := httptest.NewRequest(http.MethodPut, "/evt-bucket?notification", strings.NewReader(putBody))
	putReq.Header.Set("Content-Type", "application/xml")
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutNotification status = %d body=%s", putRec.Code, putRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/evt-bucket?notification", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetNotification status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "demo-fn") || !strings.Contains(getRec.Body.String(), "ObjectCreated") {
		t.Fatalf("body = %s", getRec.Body.String())
	}
}

func TestHandler_listObjectVersions_andDeleteWithVersionID(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)

	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, httptest.NewRequest(http.MethodPut, "/ver-bucket", nil))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status = %d", createRec.Code)
	}

	verReq := httptest.NewRequest(http.MethodPut, "/ver-bucket?versioning",
		strings.NewReader(`<VersioningConfiguration><Status>Enabled</Status></VersioningConfiguration>`))
	verRec := httptest.NewRecorder()
	h.ServeHTTP(verRec, verReq)
	if verRec.Code != http.StatusOK {
		t.Fatalf("PutBucketVersioning status = %d body=%s", verRec.Code, verRec.Body.String())
	}

	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/ver-bucket/demo.tfstate", strings.NewReader("state")))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutObject status = %d", putRec.Code)
	}
	vid := putRec.Header().Get("x-amz-version-id")
	if vid == "" || vid == "null" {
		t.Fatalf("missing version id header: %q", vid)
	}

	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/ver-bucket?versions", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListObjectVersions status = %d body=%s", listRec.Code, listRec.Body.String())
	}
	body := listRec.Body.String()
	if !strings.Contains(body, "ListVersionsResult") || !strings.Contains(body, "<VersionId>"+vid+"</VersionId>") {
		t.Fatalf("body = %s", body)
	}

	deleteBody := `<?xml version="1.0" encoding="UTF-8"?>
<Delete xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Quiet>true</Quiet>
  <Object><Key>demo.tfstate</Key><VersionId>` + vid + `</VersionId></Object>
</Delete>`
	delReq := httptest.NewRequest(http.MethodPost, "/ver-bucket?delete", strings.NewReader(deleteBody))
	delReq.Header.Set("Content-Type", "application/xml")
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteObjects status = %d body=%s", delRec.Code, delRec.Body.String())
	}

	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, httptest.NewRequest(http.MethodHead, "/ver-bucket/demo.tfstate", nil))
	if headRec.Code != http.StatusNotFound {
		t.Fatalf("object should be gone, status=%d", headRec.Code)
	}
}

func TestHandler_putGetNotificationConfiguration_AWS_SDK(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	ctx := context.Background()
	client, err := verifys3.NewSimulithClient(ctx, "us-east-1", srv.URL)
	if err != nil {
		t.Fatalf("NewSimulithClient: %v", err)
	}
	bucket := "sdk-notify-bucket"
	if _, err := client.CreateBucket(ctx, &awss3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	fnArn := "arn:aws:lambda:us-east-1:000000000000:function:evt-fn"
	if _, err := client.PutBucketNotificationConfiguration(ctx, &awss3.PutBucketNotificationConfigurationInput{
		Bucket: aws.String(bucket),
		NotificationConfiguration: &types.NotificationConfiguration{
			LambdaFunctionConfigurations: []types.LambdaFunctionConfiguration{{
				Id:                aws.String("cfg1"),
				LambdaFunctionArn: aws.String(fnArn),
				Events:            []types.Event{"s3:ObjectCreated:*"},
			}},
		},
	}); err != nil {
		t.Fatalf("PutBucketNotificationConfiguration: %v", err)
	}
	stored, err := store.GetBucketNotificationConfiguration(ctx, bucket)
	if err != nil {
		t.Fatalf("store get: %v", err)
	}
	if len(stored.LambdaFunctionConfigurations) != 1 {
		t.Fatalf("stored lambda configs = %d after put", len(stored.LambdaFunctionConfigurations))
	}
	got, err := client.GetBucketNotificationConfiguration(ctx, &awss3.GetBucketNotificationConfigurationInput{
		Bucket: aws.String(bucket),
	})
	if err != nil {
		t.Fatalf("GetBucketNotificationConfiguration: %v", err)
	}
	if len(got.LambdaFunctionConfigurations) != 1 {
		t.Fatalf("lambda configs = %d", len(got.LambdaFunctionConfigurations))
	}
	if aws.ToString(got.LambdaFunctionConfigurations[0].LambdaFunctionArn) != fnArn {
		t.Fatalf("arn = %q", aws.ToString(got.LambdaFunctionConfigurations[0].LambdaFunctionArn))
	}
}
