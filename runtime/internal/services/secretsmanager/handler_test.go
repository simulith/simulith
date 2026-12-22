package secretsmanager

import (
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

func TestCreateSecret_get_list_delete(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateSecret", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Name":"demo-secret","SecretString":"hunter2","Description":"demo"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateSecret status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ARN       string `json:"ARN"`
		Name      string `json:"Name"`
		VersionId string `json:"VersionId"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Name != "demo-secret" || created.ARN == "" || created.VersionId == "" {
		t.Fatalf("unexpected create response: %+v", created)
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetSecretValue", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(getRec, getOp, []byte(`{"SecretId":"demo-secret"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetSecretValue status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var got struct {
		SecretString string `json:"SecretString"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if got.SecretString != "hunter2" {
		t.Fatalf("SecretString = %q", got.SecretString)
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListSecrets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListSecrets status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	delRec := httptest.NewRecorder()
	delOp := contracts.Operation{Name: "DeleteSecret", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(delRec, delOp, []byte(`{"SecretId":"demo-secret","ForceDeleteWithoutRecovery":true}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteSecret status=%d body=%s", delRec.Code, delRec.Body.String())
	}

	missRec := httptest.NewRecorder()
	h.ServeOperation(missRec, getOp, []byte(`{"SecretId":"demo-secret"}`))
	if missRec.Code != http.StatusBadRequest {
		t.Fatalf("GetSecretValue after delete status=%d body=%s", missRec.Code, missRec.Body.String())
	}
}

func TestCreateSecret_terraformLifecycle(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createOp := contracts.Operation{Name: "CreateSecret", Protocol: contracts.JSONProtocol11}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, createOp, []byte(`{"Name":"tf-secret","Description":"terraform"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateSecret status=%d body=%s", rec.Code, rec.Body.String())
	}

	descOp := contracts.Operation{Name: "DescribeSecret", Protocol: contracts.JSONProtocol11}
	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, descOp, []byte(`{"SecretId":"tf-secret"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeSecret status=%d body=%s", descRec.Code, descRec.Body.String())
	}

	putOp := contracts.Operation{Name: "PutSecretValue", Protocol: contracts.JSONProtocol11}
	putRec := httptest.NewRecorder()
	h.ServeOperation(putRec, putOp, []byte(`{"SecretId":"tf-secret","SecretString":"{\"managed_by\":\"terraform\"}"}`))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutSecretValue status=%d body=%s", putRec.Code, putRec.Body.String())
	}
	var putResp struct {
		VersionId string `json:"VersionId"`
	}
	if err := json.Unmarshal(putRec.Body.Bytes(), &putResp); err != nil {
		t.Fatalf("decode PutSecretValue: %v", err)
	}
	if putResp.VersionId == "" {
		t.Fatal("PutSecretValue missing VersionId")
	}

	polOp := contracts.Operation{Name: "GetResourcePolicy", Protocol: contracts.JSONProtocol11}
	polRec := httptest.NewRecorder()
	h.ServeOperation(polRec, polOp, []byte(`{"SecretId":"tf-secret"}`))
	if polRec.Code != http.StatusOK {
		t.Fatalf("GetResourcePolicy status=%d body=%s", polRec.Code, polRec.Body.String())
	}
	var pol struct {
		ResourcePolicy string `json:"ResourcePolicy"`
	}
	if err := json.Unmarshal(polRec.Body.Bytes(), &pol); err != nil {
		t.Fatalf("decode GetResourcePolicy: %v", err)
	}
	if pol.ResourcePolicy == "" {
		t.Fatal("GetResourcePolicy returned empty ResourcePolicy")
	}

	getOp := contracts.Operation{Name: "GetSecretValue", Protocol: contracts.JSONProtocol11}
	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, getOp, []byte(`{"SecretId":"tf-secret","VersionId":"`+putResp.VersionId+`"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetSecretValue status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var got struct {
		VersionStages []string `json:"VersionStages"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GetSecretValue: %v", err)
	}
	if len(got.VersionStages) != 1 || got.VersionStages[0] != "AWSCURRENT" {
		t.Fatalf("VersionStages = %#v want [AWSCURRENT]", got.VersionStages)
	}
}

func TestTagResource_roundTrip(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateSecret", Protocol: contracts.JSONProtocol11}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, createOp, []byte(`{"Name":"tagged-secret","SecretString":"x"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateSecret status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		ARN string `json:"ARN"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	tagOp := contracts.Operation{Name: "TagResource", Protocol: contracts.JSONProtocol11}
	tagRec := httptest.NewRecorder()
	tagBody := []byte(`{"SecretId":"` + created.ARN + `","Tags":[{"Key":"Environment","Value":"dev"},{"Key":"ManagedBy","Value":"terraform"}]}`)
	h.ServeOperation(tagRec, tagOp, tagBody)
	if tagRec.Code != http.StatusOK {
		t.Fatalf("TagResource status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListSecrets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListSecrets status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listed struct {
		SecretList []struct {
			Name string `json:"Name"`
			Tags []struct {
				Key   string `json:"Key"`
				Value string `json:"Value"`
			} `json:"Tags"`
		} `json:"SecretList"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode ListSecrets: %v", err)
	}
	var found bool
	for _, entry := range listed.SecretList {
		if entry.Name != "tagged-secret" {
			continue
		}
		found = true
		if len(entry.Tags) != 2 {
			t.Fatalf("ListSecrets tags = %#v", entry.Tags)
		}
	}
	if !found {
		t.Fatalf("tagged-secret missing from ListSecrets")
	}

	descOp := contracts.Operation{Name: "DescribeSecret", Protocol: contracts.JSONProtocol11}
	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, descOp, []byte(`{"SecretId":"`+created.ARN+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeSecret status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var described struct {
		Tags []struct {
			Key   string `json:"Key"`
			Value string `json:"Value"`
		} `json:"Tags"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &described); err != nil {
		t.Fatalf("decode DescribeSecret: %v", err)
	}
	if len(described.Tags) != 2 {
		t.Fatalf("Tags = %#v", described.Tags)
	}

	untagOp := contracts.Operation{Name: "UntagResource", Protocol: contracts.JSONProtocol11}
	untagRec := httptest.NewRecorder()
	h.ServeOperation(untagRec, untagOp, []byte(`{"SecretId":"`+created.ARN+`","TagKeys":["ManagedBy"]}`))
	if untagRec.Code != http.StatusOK {
		t.Fatalf("UntagResource status=%d body=%s", untagRec.Code, untagRec.Body.String())
	}

	descRec2 := httptest.NewRecorder()
	h.ServeOperation(descRec2, descOp, []byte(`{"SecretId":"`+created.ARN+`"}`))
	var described2 struct {
		Tags []struct {
			Key   string `json:"Key"`
			Value string `json:"Value"`
		} `json:"Tags"`
	}
	if err := json.Unmarshal(descRec2.Body.Bytes(), &described2); err != nil {
		t.Fatalf("decode DescribeSecret: %v", err)
	}
	if len(described2.Tags) != 1 || described2.Tags[0].Key != "Environment" {
		t.Fatalf("Tags after untag = %#v", described2.Tags)
	}
}

func TestCreateSecret_duplicate(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateSecret", Protocol: contracts.JSONProtocol11}
	body := []byte(`{"Name":"dup","SecretString":"x"}`)

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("first CreateSecret status=%d", rec.Code)
	}

	dupRec := httptest.NewRecorder()
	h.ServeOperation(dupRec, op, body)
	if dupRec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate CreateSecret status=%d body=%s", dupRec.Code, dupRec.Body.String())
	}
}
