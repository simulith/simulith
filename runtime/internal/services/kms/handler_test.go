package kms

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewHandler(store, "us-east-1", "123456789012")
}

func TestKMS_createDescribeAliasEncryptDecrypt(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateKey", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Description":"demoapp dev CMK"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateKey status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		KeyMetadata struct {
			KeyId string `json:"KeyId"`
			Arn   string `json:"Arn"`
		} `json:"KeyMetadata"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.KeyMetadata.KeyId == "" || created.KeyMetadata.Arn == "" {
		t.Fatalf("unexpected create: %+v", created)
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeKey", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(descRec, descOp, []byte(`{"KeyId":"`+created.KeyMetadata.KeyId+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeKey status=%d body=%s", descRec.Code, descRec.Body.String())
	}

	aliasRec := httptest.NewRecorder()
	aliasOp := contracts.Operation{Name: "CreateAlias", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(aliasRec, aliasOp, []byte(`{"AliasName":"alias/demoapp-dev","TargetKeyId":"`+created.KeyMetadata.KeyId+`"}`))
	if aliasRec.Code != http.StatusOK {
		t.Fatalf("CreateAlias status=%d body=%s", aliasRec.Code, aliasRec.Body.String())
	}

	key2Rec := httptest.NewRecorder()
	key2Op := contracts.Operation{Name: "CreateKey", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(key2Rec, key2Op, []byte(`{"Description":"rotation target"}`))
	if key2Rec.Code != http.StatusOK {
		t.Fatalf("CreateKey status=%d body=%s", key2Rec.Code, key2Rec.Body.String())
	}
	var key2 struct {
		KeyMetadata struct {
			KeyId string `json:"KeyId"`
		} `json:"KeyMetadata"`
	}
	if err := json.Unmarshal(key2Rec.Body.Bytes(), &key2); err != nil {
		t.Fatalf("decode key2: %v", err)
	}
	updateAliasRec := httptest.NewRecorder()
	updateAliasOp := contracts.Operation{Name: "UpdateAlias", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(updateAliasRec, updateAliasOp, []byte(`{"AliasName":"alias/demoapp-dev","TargetKeyId":"`+key2.KeyMetadata.KeyId+`"}`))
	if updateAliasRec.Code != http.StatusOK {
		t.Fatalf("UpdateAlias status=%d body=%s", updateAliasRec.Code, updateAliasRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListAliases", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{"KeyId":"`+created.KeyMetadata.KeyId+`"}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListAliases status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	plainB64 := base64.StdEncoding.EncodeToString([]byte("db-secret-payload"))
	encRec := httptest.NewRecorder()
	encOp := contracts.Operation{Name: "Encrypt", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(encRec, encOp, []byte(`{"KeyId":"alias/demoapp-dev","Plaintext":"`+plainB64+`"}`))
	if encRec.Code != http.StatusOK {
		t.Fatalf("Encrypt status=%d body=%s", encRec.Code, encRec.Body.String())
	}
	var encResp struct {
		CiphertextBlob string `json:"CiphertextBlob"`
		KeyId          string `json:"KeyId"`
	}
	if err := json.Unmarshal(encRec.Body.Bytes(), &encResp); err != nil {
		t.Fatalf("decode encrypt: %v", err)
	}
	if encResp.CiphertextBlob == "" || encResp.KeyId != key2.KeyMetadata.KeyId {
		t.Fatalf("unexpected encrypt: %+v", encResp)
	}

	decRec := httptest.NewRecorder()
	decOp := contracts.Operation{Name: "Decrypt", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(decRec, decOp, []byte(`{"CiphertextBlob":"`+encResp.CiphertextBlob+`"}`))
	if decRec.Code != http.StatusOK {
		t.Fatalf("Decrypt status=%d body=%s", decRec.Code, decRec.Body.String())
	}
	var decResp struct {
		Plaintext string `json:"Plaintext"`
	}
	if err := json.Unmarshal(decRec.Body.Bytes(), &decResp); err != nil {
		t.Fatalf("decode decrypt: %v", err)
	}
	if decResp.Plaintext != plainB64 {
		t.Fatalf("Plaintext = %q want %q", decResp.Plaintext, plainB64)
	}
}

func TestKMS_deleteAliasScheduleKeyDeletion(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	rec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateKey", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(rec, createOp, []byte(`{"Description":"terraform destroy CMK"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateKey status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		KeyMetadata struct {
			KeyId string `json:"KeyId"`
		} `json:"KeyMetadata"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	keyID := created.KeyMetadata.KeyId
	aliasName := "alias/demoapp-dev-secrets"

	aliasRec := httptest.NewRecorder()
	aliasOp := contracts.Operation{Name: "CreateAlias", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(aliasRec, aliasOp, []byte(`{"AliasName":"`+aliasName+`","TargetKeyId":"`+keyID+`"}`))
	if aliasRec.Code != http.StatusOK {
		t.Fatalf("CreateAlias status=%d body=%s", aliasRec.Code, aliasRec.Body.String())
	}

	scheduleRec := httptest.NewRecorder()
	scheduleOp := contracts.Operation{Name: "ScheduleKeyDeletion", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(scheduleRec, scheduleOp, []byte(`{"KeyId":"`+keyID+`","PendingWindowInDays":7}`))
	if scheduleRec.Code != http.StatusBadRequest {
		t.Fatalf("ScheduleKeyDeletion with alias status=%d want 400 body=%s", scheduleRec.Code, scheduleRec.Body.String())
	}

	delAliasRec := httptest.NewRecorder()
	delAliasOp := contracts.Operation{Name: "DeleteAlias", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(delAliasRec, delAliasOp, []byte(`{"AliasName":"`+aliasName+`"}`))
	if delAliasRec.Code != http.StatusOK {
		t.Fatalf("DeleteAlias status=%d body=%s", delAliasRec.Code, delAliasRec.Body.String())
	}

	scheduleRec2 := httptest.NewRecorder()
	h.ServeOperation(scheduleRec2, scheduleOp, []byte(`{"KeyId":"`+keyID+`","PendingWindowInDays":7}`))
	if scheduleRec2.Code != http.StatusOK {
		t.Fatalf("ScheduleKeyDeletion status=%d body=%s", scheduleRec2.Code, scheduleRec2.Body.String())
	}
	var scheduleResp struct {
		KeyId        string  `json:"KeyId"`
		DeletionDate float64 `json:"DeletionDate"`
	}
	if err := json.Unmarshal(scheduleRec2.Body.Bytes(), &scheduleResp); err != nil {
		t.Fatalf("decode schedule: %v", err)
	}
	if scheduleResp.KeyId != keyID || scheduleResp.DeletionDate <= 0 {
		t.Fatalf("unexpected schedule response: %+v", scheduleResp)
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeKey", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(descRec, descOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if descRec.Code != http.StatusBadRequest {
		t.Fatalf("DescribeKey after delete status=%d want 404 body=%s", descRec.Code, descRec.Body.String())
	}
}

func TestKMS_createKeyStoresTags(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateKey", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Description":"create-with-tags","Tags":[{"TagKey":"Environment","TagValue":"dev"}]}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateKey status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		KeyMetadata struct {
			KeyId string `json:"KeyId"`
		} `json:"KeyMetadata"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListResourceTags", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{"KeyId":"`+created.KeyMetadata.KeyId+`"}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListResourceTags status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Tags []struct {
			TagKey   string `json:"TagKey"`
			TagValue string `json:"TagValue"`
		} `json:"Tags"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list tags: %v", err)
	}
	if len(listResp.Tags) != 1 || listResp.Tags[0].TagKey != "Environment" {
		t.Fatalf("unexpected tags: %+v", listResp.Tags)
	}
}

func TestKMS_tagResourceListResourceTags(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateKey", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, createOp, []byte(`{"Description":"terraform tags CMK"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateKey status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		KeyMetadata struct {
			KeyId string `json:"KeyId"`
		} `json:"KeyMetadata"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	keyID := created.KeyMetadata.KeyId

	tagRec := httptest.NewRecorder()
	tagOp := contracts.Operation{Name: "TagResource", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(tagRec, tagOp, []byte(`{"KeyId":"`+keyID+`","Tags":[{"TagKey":"Environment","TagValue":"dev"},{"TagKey":"ManagedBy","TagValue":"terraform"}]}`))
	if tagRec.Code != http.StatusOK {
		t.Fatalf("TagResource status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListResourceTags", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListResourceTags status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Tags []struct {
			TagKey   string `json:"TagKey"`
			TagValue string `json:"TagValue"`
		} `json:"Tags"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list tags: %v", err)
	}
	if len(listResp.Tags) != 2 {
		t.Fatalf("Tags len=%d want 2: %+v", len(listResp.Tags), listResp.Tags)
	}

	untagRec := httptest.NewRecorder()
	untagOp := contracts.Operation{Name: "UntagResource", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(untagRec, untagOp, []byte(`{"KeyId":"`+keyID+`","TagKeys":["ManagedBy"]}`))
	if untagRec.Code != http.StatusOK {
		t.Fatalf("UntagResource status=%d body=%s", untagRec.Code, untagRec.Body.String())
	}

	listRec2 := httptest.NewRecorder()
	h.ServeOperation(listRec2, listOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if err := json.Unmarshal(listRec2.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list tags after untag: %v", err)
	}
	if len(listResp.Tags) != 1 || listResp.Tags[0].TagKey != "Environment" {
		t.Fatalf("unexpected tags after untag: %+v", listResp.Tags)
	}
}

func TestKMS_enableDisableKeyRotation(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateKey", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Description":"demoapp rotation CMK"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateKey status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		KeyMetadata struct {
			KeyId string `json:"KeyId"`
		} `json:"KeyMetadata"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	keyID := created.KeyMetadata.KeyId

	statusOp := contracts.Operation{Name: "GetKeyRotationStatus", Protocol: contracts.JSONProtocol11}
	statusRec := httptest.NewRecorder()
	h.ServeOperation(statusRec, statusOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if statusRec.Code != http.StatusOK {
		t.Fatalf("GetKeyRotationStatus status=%d body=%s", statusRec.Code, statusRec.Body.String())
	}
	var status struct {
		KeyRotationEnabled   bool `json:"KeyRotationEnabled"`
		RotationPeriodInDays *int `json:"RotationPeriodInDays"`
	}
	if err := json.Unmarshal(statusRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.KeyRotationEnabled {
		t.Fatal("expected KeyRotationEnabled false after CreateKey")
	}
	if status.RotationPeriodInDays != nil {
		t.Fatal("expected no RotationPeriodInDays before rotation is enabled")
	}

	enableRec := httptest.NewRecorder()
	enableOp := contracts.Operation{Name: "EnableKeyRotation", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(enableRec, enableOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if enableRec.Code != http.StatusOK {
		t.Fatalf("EnableKeyRotation status=%d body=%s", enableRec.Code, enableRec.Body.String())
	}

	statusRec2 := httptest.NewRecorder()
	h.ServeOperation(statusRec2, statusOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if err := json.Unmarshal(statusRec2.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status after enable: %v", err)
	}
	if !status.KeyRotationEnabled {
		t.Fatal("expected KeyRotationEnabled true after EnableKeyRotation")
	}
	if status.RotationPeriodInDays == nil || *status.RotationPeriodInDays != 365 {
		t.Fatalf("expected RotationPeriodInDays 365, got %v", status.RotationPeriodInDays)
	}

	disableRec := httptest.NewRecorder()
	disableOp := contracts.Operation{Name: "DisableKeyRotation", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(disableRec, disableOp, []byte(`{"KeyId":"`+keyID+`"}`))
	if disableRec.Code != http.StatusOK {
		t.Fatalf("DisableKeyRotation status=%d body=%s", disableRec.Code, disableRec.Body.String())
	}

	statusRec3 := httptest.NewRecorder()
	h.ServeOperation(statusRec3, statusOp, []byte(`{"KeyId":"`+keyID+`"}`))
	status = struct {
		KeyRotationEnabled   bool `json:"KeyRotationEnabled"`
		RotationPeriodInDays *int `json:"RotationPeriodInDays"`
	}{}
	if err := json.Unmarshal(statusRec3.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status after disable: %v", err)
	}
	if status.KeyRotationEnabled {
		t.Fatal("expected KeyRotationEnabled false after DisableKeyRotation")
	}
	if status.RotationPeriodInDays != nil {
		t.Fatal("expected no RotationPeriodInDays after DisableKeyRotation")
	}

	missingRec := httptest.NewRecorder()
	h.ServeOperation(missingRec, enableOp, []byte(`{"KeyId":"00000000-0000-0000-0000-000000000000"}`))
	if missingRec.Code != http.StatusBadRequest {
		t.Fatalf("EnableKeyRotation missing key status=%d want 400 body=%s", missingRec.Code, missingRec.Body.String())
	}
}
