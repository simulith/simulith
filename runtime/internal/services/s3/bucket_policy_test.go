package s3

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestHandler_bucketPolicyAndPublicAccessBlock(t *testing.T) {
	t.Parallel()
	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{ValidateSignatures: false}, store)
	if err := h.EnsureLayout(t.Context()); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}

	putBucket := httptest.NewRecorder()
	h.ServeHTTP(putBucket, httptest.NewRequest(http.MethodPut, "/policy-test-bucket", nil))
	if putBucket.Code != http.StatusOK {
		t.Fatalf("CreateBucket status=%d", putBucket.Code)
	}

	pabBody := `<PublicAccessBlockConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
<BlockPublicAcls>true</BlockPublicAcls>
<IgnorePublicAcls>true</IgnorePublicAcls>
<BlockPublicPolicy>true</BlockPublicPolicy>
<RestrictPublicBuckets>true</RestrictPublicBuckets>
</PublicAccessBlockConfiguration>`
	putPAB := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/policy-test-bucket?publicAccessBlock", strings.NewReader(pabBody))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential=test/20260101/us-east-1/s3/aws4_request")
	h.ServeHTTP(putPAB, req)
	if putPAB.Code != http.StatusOK {
		t.Fatalf("PutPublicAccessBlock status=%d body=%s", putPAB.Code, putPAB.Body.String())
	}

	getPAB := httptest.NewRecorder()
	h.ServeHTTP(getPAB, httptest.NewRequest(http.MethodGet, "/policy-test-bucket?publicAccessBlock", nil))
	if getPAB.Code != http.StatusOK {
		t.Fatalf("GetPublicAccessBlock status=%d body=%s", getPAB.Code, getPAB.Body.String())
	}
	if !strings.Contains(getPAB.Body.String(), "<BlockPublicAcls>true</BlockPublicAcls>") {
		t.Fatalf("unexpected PAB body: %s", getPAB.Body.String())
	}

	policy := `{"Version":"2012-10-17","Statement":[]}`
	putPolicy := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/policy-test-bucket?policy", strings.NewReader(policy))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential=test/20260101/us-east-1/s3/aws4_request")
	h.ServeHTTP(putPolicy, req)
	if putPolicy.Code != http.StatusOK {
		t.Fatalf("PutBucketPolicy status=%d body=%s", putPolicy.Code, putPolicy.Body.String())
	}

	getPolicy := httptest.NewRecorder()
	h.ServeHTTP(getPolicy, httptest.NewRequest(http.MethodGet, "/policy-test-bucket?policy", nil))
	if getPolicy.Code != http.StatusOK {
		t.Fatalf("GetBucketPolicy status=%d body=%s", getPolicy.Code, getPolicy.Body.String())
	}
	if strings.TrimSpace(getPolicy.Body.String()) != policy {
		t.Fatalf("policy body=%q want=%q", getPolicy.Body.String(), policy)
	}

	delPolicy := httptest.NewRecorder()
	h.ServeHTTP(delPolicy, httptest.NewRequest(http.MethodDelete, "/policy-test-bucket?policy", nil))
	if delPolicy.Code != http.StatusNoContent {
		t.Fatalf("DeleteBucketPolicy status=%d", delPolicy.Code)
	}

	getMissing := httptest.NewRecorder()
	h.ServeHTTP(getMissing, httptest.NewRequest(http.MethodGet, "/policy-test-bucket?policy", nil))
	if getMissing.Code != http.StatusNotFound {
		t.Fatalf("GetBucketPolicy missing status=%d", getMissing.Code)
	}
}
