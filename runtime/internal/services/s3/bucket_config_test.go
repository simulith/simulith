package s3

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestHandler_bucketStateConfig(t *testing.T) {
	t.Parallel()
	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{ValidateSignatures: false}, store)
	if err := h.EnsureLayout(t.Context()); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}

	create := httptest.NewRecorder()
	h.ServeHTTP(create, httptest.NewRequest(http.MethodPut, "/tf-state-bucket", nil))
	if create.Code != http.StatusOK {
		t.Fatalf("CreateBucket status=%d", create.Code)
	}

	getUnsetEnc := httptest.NewRecorder()
	h.ServeHTTP(getUnsetEnc, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?encryption", nil))
	if getUnsetEnc.Code != http.StatusNotFound {
		t.Fatalf("GetBucketEncryption unset status=%d body=%s", getUnsetEnc.Code, getUnsetEnc.Body.String())
	}

	putVer := httptest.NewRecorder()
	h.ServeHTTP(putVer, httptest.NewRequest(http.MethodPut, "/tf-state-bucket?versioning",
		strings.NewReader(`<VersioningConfiguration><Status>Enabled</Status></VersioningConfiguration>`)))
	if putVer.Code != http.StatusOK {
		t.Fatalf("PutBucketVersioning status=%d body=%s", putVer.Code, putVer.Body.String())
	}
	getVer := httptest.NewRecorder()
	h.ServeHTTP(getVer, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?versioning", nil))
	if getVer.Code != http.StatusOK || !strings.Contains(getVer.Body.String(), "<Status>Enabled</Status>") {
		t.Fatalf("GetBucketVersioning status=%d body=%s", getVer.Code, getVer.Body.String())
	}

	putEnc := httptest.NewRecorder()
	h.ServeHTTP(putEnc, httptest.NewRequest(http.MethodPut, "/tf-state-bucket?encryption",
		strings.NewReader(`<ServerSideEncryptionConfiguration><Rule><ApplyServerSideEncryptionByDefault><SSEAlgorithm>AES256</SSEAlgorithm></ApplyServerSideEncryptionByDefault><BucketKeyEnabled>true</BucketKeyEnabled></Rule></ServerSideEncryptionConfiguration>`)))
	if putEnc.Code != http.StatusOK {
		t.Fatalf("PutBucketEncryption status=%d body=%s", putEnc.Code, putEnc.Body.String())
	}
	getEnc := httptest.NewRecorder()
	h.ServeHTTP(getEnc, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?encryption", nil))
	if getEnc.Code != http.StatusOK || !strings.Contains(getEnc.Body.String(), "AES256") {
		t.Fatalf("GetBucketEncryption status=%d body=%s", getEnc.Code, getEnc.Body.String())
	}

	life := `<LifecycleConfiguration><Rule><ID>cleanup-old-versions</ID><Status>Enabled</Status></Rule></LifecycleConfiguration>`
	putLife := httptest.NewRecorder()
	h.ServeHTTP(putLife, httptest.NewRequest(http.MethodPut, "/tf-state-bucket?lifecycle", strings.NewReader(life)))
	if putLife.Code != http.StatusOK {
		t.Fatalf("PutBucketLifecycle status=%d body=%s", putLife.Code, putLife.Body.String())
	}
	getLife := httptest.NewRecorder()
	h.ServeHTTP(getLife, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?lifecycle", nil))
	if getLife.Code != http.StatusOK || !strings.Contains(getLife.Body.String(), "cleanup-old-versions") {
		t.Fatalf("GetBucketLifecycle status=%d body=%s", getLife.Code, getLife.Body.String())
	}

	putTags := httptest.NewRecorder()
	h.ServeHTTP(putTags, httptest.NewRequest(http.MethodPut, "/tf-state-bucket?tagging",
		strings.NewReader(`<Tagging><TagSet><Tag><Key>Purpose</Key><Value>terraform-state-storage</Value></Tag></TagSet></Tagging>`)))
	if putTags.Code != http.StatusOK {
		t.Fatalf("PutBucketTagging status=%d body=%s", putTags.Code, putTags.Body.String())
	}
	getTags := httptest.NewRecorder()
	h.ServeHTTP(getTags, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?tagging", nil))
	if getTags.Code != http.StatusOK || !strings.Contains(getTags.Body.String(), "terraform-state-storage") {
		t.Fatalf("GetBucketTagging status=%d body=%s", getTags.Code, getTags.Body.String())
	}

	delLife := httptest.NewRecorder()
	h.ServeHTTP(delLife, httptest.NewRequest(http.MethodDelete, "/tf-state-bucket?lifecycle", nil))
	if delLife.Code != http.StatusNoContent {
		t.Fatalf("DeleteBucketLifecycle status=%d body=%s", delLife.Code, delLife.Body.String())
	}
	getLifeGone := httptest.NewRecorder()
	h.ServeHTTP(getLifeGone, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?lifecycle", nil))
	if getLifeGone.Code != http.StatusNotFound {
		t.Fatalf("GetBucketLifecycle after delete status=%d", getLifeGone.Code)
	}

	delEnc := httptest.NewRecorder()
	h.ServeHTTP(delEnc, httptest.NewRequest(http.MethodDelete, "/tf-state-bucket?encryption", nil))
	if delEnc.Code != http.StatusNoContent {
		t.Fatalf("DeleteBucketEncryption status=%d body=%s", delEnc.Code, delEnc.Body.String())
	}
	getEncGone := httptest.NewRecorder()
	h.ServeHTTP(getEncGone, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?encryption", nil))
	if getEncGone.Code != http.StatusNotFound {
		t.Fatalf("GetBucketEncryption after delete status=%d", getEncGone.Code)
	}

	getUnsetCORS := httptest.NewRecorder()
	h.ServeHTTP(getUnsetCORS, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?cors", nil))
	if getUnsetCORS.Code != http.StatusNotFound || !strings.Contains(getUnsetCORS.Body.String(), "NoSuchCORSConfiguration") {
		t.Fatalf("GetBucketCors unset status=%d body=%s", getUnsetCORS.Code, getUnsetCORS.Body.String())
	}
	corsBody := `<CORSConfiguration><CORSRule><AllowedOrigin>https://example.com</AllowedOrigin><AllowedMethod>GET</AllowedMethod><AllowedMethod>PUT</AllowedMethod><AllowedHeader>*</AllowedHeader><MaxAgeSeconds>3000</MaxAgeSeconds></CORSRule></CORSConfiguration>`
	putCORS := httptest.NewRecorder()
	h.ServeHTTP(putCORS, httptest.NewRequest(http.MethodPut, "/tf-state-bucket?cors", strings.NewReader(corsBody)))
	if putCORS.Code != http.StatusOK {
		t.Fatalf("PutBucketCors status=%d body=%s", putCORS.Code, putCORS.Body.String())
	}
	getCORS := httptest.NewRecorder()
	h.ServeHTTP(getCORS, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?cors", nil))
	if getCORS.Code != http.StatusOK || !strings.Contains(getCORS.Body.String(), "https://example.com") || !strings.Contains(getCORS.Body.String(), "3000") {
		t.Fatalf("GetBucketCors status=%d body=%s", getCORS.Code, getCORS.Body.String())
	}
	delCORS := httptest.NewRecorder()
	h.ServeHTTP(delCORS, httptest.NewRequest(http.MethodDelete, "/tf-state-bucket?cors", nil))
	if delCORS.Code != http.StatusNoContent {
		t.Fatalf("DeleteBucketCors status=%d body=%s", delCORS.Code, delCORS.Body.String())
	}
	getCORSGone := httptest.NewRecorder()
	h.ServeHTTP(getCORSGone, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?cors", nil))
	if getCORSGone.Code != http.StatusNotFound {
		t.Fatalf("GetBucketCors after delete status=%d", getCORSGone.Code)
	}

	delTags := httptest.NewRecorder()
	h.ServeHTTP(delTags, httptest.NewRequest(http.MethodDelete, "/tf-state-bucket?tagging", nil))
	if delTags.Code != http.StatusNoContent {
		t.Fatalf("DeleteBucketTagging status=%d body=%s", delTags.Code, delTags.Body.String())
	}
	getTagsGone := httptest.NewRecorder()
	h.ServeHTTP(getTagsGone, httptest.NewRequest(http.MethodGet, "/tf-state-bucket?tagging", nil))
	if getTagsGone.Code != http.StatusNotFound || !strings.Contains(getTagsGone.Body.String(), "NoSuchTagSet") {
		t.Fatalf("GetBucketTagging after delete status=%d body=%s", getTagsGone.Code, getTagsGone.Body.String())
	}
}

func TestHandler_putBucketEncryption_kms(t *testing.T) {
	t.Parallel()
	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{ValidateSignatures: false, Region: "us-east-1"}, store)
	if err := h.EnsureLayout(t.Context()); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}
	keyID := "11111111-1111-4111-8111-111111111111"
	if err := store.CreateKey(t.Context(), state.StoredKMSKey{
		KeyID:   keyID,
		ARN:     "arn:aws:kms:us-east-1:123456789012:key/" + keyID,
		Enabled: true,
	}); err != nil {
		t.Fatalf("CreateKey: %v", err)
	}
	arn := "arn:aws:kms:us-east-1:123456789012:key/" + keyID

	create := httptest.NewRecorder()
	h.ServeHTTP(create, httptest.NewRequest(http.MethodPut, "/kms-enc-bucket", nil))
	if create.Code != http.StatusOK {
		t.Fatalf("CreateBucket status=%d", create.Code)
	}

	putEnc := httptest.NewRecorder()
	body := `<ServerSideEncryptionConfiguration><Rule><ApplyServerSideEncryptionByDefault><SSEAlgorithm>aws:kms</SSEAlgorithm><KMSMasterKeyID>` + arn + `</KMSMasterKeyID></ApplyServerSideEncryptionByDefault></Rule></ServerSideEncryptionConfiguration>`
	h.ServeHTTP(putEnc, httptest.NewRequest(http.MethodPut, "/kms-enc-bucket?encryption", strings.NewReader(body)))
	if putEnc.Code != http.StatusOK {
		t.Fatalf("PutBucketEncryption kms status=%d body=%s", putEnc.Code, putEnc.Body.String())
	}
	getEnc := httptest.NewRecorder()
	h.ServeHTTP(getEnc, httptest.NewRequest(http.MethodGet, "/kms-enc-bucket?encryption", nil))
	if getEnc.Code != http.StatusOK {
		t.Fatalf("GetBucketEncryption kms status=%d body=%s", getEnc.Code, getEnc.Body.String())
	}
	if !strings.Contains(getEnc.Body.String(), "aws:kms") || !strings.Contains(getEnc.Body.String(), keyID) {
		t.Fatalf("GetBucketEncryption kms body=%s", getEnc.Body.String())
	}

	badKey := httptest.NewRecorder()
	h.ServeHTTP(badKey, httptest.NewRequest(http.MethodPut, "/kms-enc-bucket?encryption",
		strings.NewReader(`<ServerSideEncryptionConfiguration><Rule><ApplyServerSideEncryptionByDefault><SSEAlgorithm>aws:kms</SSEAlgorithm><KMSMasterKeyID>missing-key</KMSMasterKeyID></ApplyServerSideEncryptionByDefault></Rule></ServerSideEncryptionConfiguration>`)))
	if badKey.Code != http.StatusBadRequest {
		t.Fatalf("PutBucketEncryption bad key status=%d body=%s", badKey.Code, badKey.Body.String())
	}
}
