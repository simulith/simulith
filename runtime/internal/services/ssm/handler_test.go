package ssm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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
	return NewHandler(store, store, "us-east-1", "000000000000")
}

func TestPutParameter_createAndGet(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}

	putBody := []byte(`{"Name":"/app/key","Value":"v1","Type":"String","Overwrite":true}`)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, putBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutParameter status=%d body=%s", rec.Code, rec.Body.String())
	}

	getOp := contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}
	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, getOp, []byte(`{"Name":"/app/key"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetParameter status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var out struct {
		Parameter APIParameter `json:"Parameter"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Parameter.Value != "v1" || out.Parameter.Version != 1 {
		t.Fatalf("parameter: %+v", out.Parameter)
	}
	if out.Parameter.Tier != "Standard" || out.Parameter.DataType != "text" {
		t.Fatalf("tier/datatype: %+v", out.Parameter)
	}
	wantARN := "arn:aws:ssm:us-east-1:000000000000:parameter/app/key"
	if out.Parameter.ARN != wantARN {
		t.Fatalf("ARN: got %q want %q", out.Parameter.ARN, wantARN)
	}
}

func TestPutParameter_alreadyExists(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	body := []byte(`{"Name":"/dup","Value":"a","Type":"String","Overwrite":true}`)

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("first put: %d %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, op, []byte(`{"Name":"/dup","Value":"b","Type":"String"}`))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec2.Code)
	}
	if got := rec2.Header().Get("x-amzn-errortype"); got != "ParameterAlreadyExists" {
		t.Fatalf("errortype: %q", got)
	}
}

func TestPutParameter_overwriteIncrementsVersion(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}

	for _, overwrite := range []bool{true, true} {
		b, _ := json.Marshal(map[string]any{
			"Name": "/v", "Value": "x", "Type": "String", "Overwrite": overwrite,
		})
		rec := httptest.NewRecorder()
		h.ServeOperation(rec, op, b)
		if rec.Code != http.StatusOK {
			t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
		}
	}

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}, []byte(`{"Name":"/v"}`))
	var out struct {
		Parameter APIParameter `json:"Parameter"`
	}
	_ = json.Unmarshal(getRec.Body.Bytes(), &out)
	if out.Parameter.Version != 2 {
		t.Fatalf("version: got %d want 2", out.Parameter.Version)
	}
}

func TestGetParameter_notFound(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}, []byte(`{"Name":"/nope"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
	if rec.Header().Get("x-amzn-errortype") != "ParameterNotFound" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestValidateParameterName_reservedPrefix(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11},
		[]byte(`{"Name":"/aws/secret","Value":"x","Type":"String","Overwrite":true}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
	if rec.Header().Get("x-amzn-errortype") != "ValidationException" {
		t.Fatalf("body=%s", rec.Body.Bytes())
	}
}

func TestDeleteParameter_success(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	delOp := contracts.Operation{Name: "DeleteParameter", Protocol: contracts.JSONProtocol11}
	getOp := contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}

	putRec := httptest.NewRecorder()
	h.ServeOperation(putRec, op, []byte(`{"Name":"/del/me","Value":"x","Type":"String","Overwrite":true}`))
	if putRec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", putRec.Code, putRec.Body.String())
	}

	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, delOp, []byte(`{"Name":"/del/me"}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", delRec.Code, delRec.Body.String())
	}
	if delRec.Body.String() != "{}\n" && delRec.Body.String() != "{}" {
		t.Fatalf("delete body: %q", delRec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, getOp, []byte(`{"Name":"/del/me"}`))
	if getRec.Header().Get("x-amzn-errortype") != "ParameterNotFound" {
		t.Fatalf("get after delete: %d %s", getRec.Code, getRec.Body.String())
	}
}

func TestDeleteParameter_notFound(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "DeleteParameter", Protocol: contracts.JSONProtocol11},
		[]byte(`{"Name":"/nope"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
	if rec.Header().Get("x-amzn-errortype") != "ParameterNotFound" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestDeleteParameter_invalidName(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "DeleteParameter", Protocol: contracts.JSONProtocol11},
		[]byte(`{"Name":"no-leading-slash"}`))
	if rec.Header().Get("x-amzn-errortype") != "ValidationException" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestDeleteParameters_successAndInvalid(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	putOp := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	delOp := contracts.Operation{Name: "DeleteParameters", Protocol: contracts.JSONProtocol11}
	getOp := contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}

	for _, body := range []string{
		`{"Name":"/batch/a","Value":"1","Type":"String","Overwrite":true}`,
		`{"Name":"/batch/b","Value":"2","Type":"String","Overwrite":true}`,
	} {
		rec := httptest.NewRecorder()
		h.ServeOperation(rec, putOp, []byte(body))
		if rec.Code != http.StatusOK {
			t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
		}
	}

	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, delOp, []byte(`{"Names":["/batch/a","/batch/b","/batch/missing","no-slash"]}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete batch: %d %s", delRec.Code, delRec.Body.String())
	}
	var out struct {
		DeletedParameters []string `json:"DeletedParameters"`
		InvalidParameters []string `json:"InvalidParameters"`
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.DeletedParameters) != 2 || out.DeletedParameters[0] != "/batch/a" || out.DeletedParameters[1] != "/batch/b" {
		t.Fatalf("deleted: %v", out.DeletedParameters)
	}
	if len(out.InvalidParameters) != 2 {
		t.Fatalf("invalid: %v", out.InvalidParameters)
	}

	for _, name := range []string{"/batch/a", "/batch/b"} {
		getRec := httptest.NewRecorder()
		h.ServeOperation(getRec, getOp, []byte(`{"Name":"`+name+`"}`))
		if getRec.Header().Get("x-amzn-errortype") != "ParameterNotFound" {
			t.Fatalf("get %s after batch delete: %d %s", name, getRec.Code, getRec.Body.String())
		}
	}
}

func TestDeleteParameters_emptyNames(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "DeleteParameters", Protocol: contracts.JSONProtocol11},
		[]byte(`{"Names":[]}`))
	if rec.Header().Get("x-amzn-errortype") != "ValidationException" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestDeleteParameters_tooManyNames(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	names := make([]string, 11)
	for i := range names {
		names[i] = fmt.Sprintf("/n/%d", i)
	}
	raw, _ := json.Marshal(map[string]any{"Names": names})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "DeleteParameters", Protocol: contracts.JSONProtocol11}, raw)
	if rec.Header().Get("x-amzn-errortype") != "ValidationException" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestServeOperation_unsupported(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "LabelParameter", Protocol: contracts.JSONProtocol11}, []byte(`{}`))
	if rec.Header().Get("x-amzn-errortype") != "ValidationException" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestParameterTags_addListRemove(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	putOp := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	name := "/app/tags/demo"

	putRec := httptest.NewRecorder()
	h.ServeOperation(putRec, putOp, []byte(`{"Name":"`+name+`","Value":"v","Type":"String"}`))
	if putRec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", putRec.Code, putRec.Body.String())
	}

	addOp := contracts.Operation{Name: "AddTagsToResource", Protocol: contracts.JSONProtocol11}
	addRec := httptest.NewRecorder()
	addBody, _ := json.Marshal(map[string]any{
		"ResourceType": "Parameter",
		"ResourceId":   name,
		"Tags": []map[string]string{
			{"Key": "Environment", "Value": "local"},
			{"Key": "Owner", "Value": "team"},
		},
	})
	h.ServeOperation(addRec, addOp, addBody)
	if addRec.Code != http.StatusOK {
		t.Fatalf("add tags: %d %s", addRec.Code, addRec.Body.String())
	}

	listOp := contracts.Operation{Name: "ListTagsForResource", Protocol: contracts.JSONProtocol11}
	listRec := httptest.NewRecorder()
	listBody, _ := json.Marshal(map[string]string{"ResourceType": "Parameter", "ResourceId": name})
	h.ServeOperation(listRec, listOp, listBody)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list tags: %d %s", listRec.Code, listRec.Body.String())
	}
	var listOut struct {
		TagList []APITag `json:"TagList"`
	}
	json.Unmarshal(listRec.Body.Bytes(), &listOut)
	if len(listOut.TagList) != 2 {
		t.Fatalf("tags: %+v", listOut.TagList)
	}

	removeOp := contracts.Operation{Name: "RemoveTagsFromResource", Protocol: contracts.JSONProtocol11}
	removeRec := httptest.NewRecorder()
	removeBody, _ := json.Marshal(map[string]any{
		"ResourceType": "Parameter",
		"ResourceId":   name,
		"TagKeys":      []string{"Owner"},
	})
	h.ServeOperation(removeRec, removeOp, removeBody)
	if removeRec.Code != http.StatusOK {
		t.Fatalf("remove tags: %d %s", removeRec.Code, removeRec.Body.String())
	}

	listRec2 := httptest.NewRecorder()
	h.ServeOperation(listRec2, listOp, listBody)
	json.Unmarshal(listRec2.Body.Bytes(), &listOut)
	if len(listOut.TagList) != 1 || listOut.TagList[0].Key != "Environment" {
		t.Fatalf("after remove: %+v", listOut.TagList)
	}
}

func TestPutParameter_overwritePreservesTags(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	putOp := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	name := "/app/tags/preserve"

	h.ServeOperation(httptest.NewRecorder(), putOp, []byte(`{
		"Name":"`+name+`","Value":"v1","Type":"String",
		"Tags":[{"Key":"Keep","Value":"yes"}]
	}`))

	h.ServeOperation(httptest.NewRecorder(), putOp, []byte(`{
		"Name":"`+name+`","Value":"v2","Type":"String","Overwrite":true
	}`))

	listRec := httptest.NewRecorder()
	listBody, _ := json.Marshal(map[string]string{"ResourceType": "Parameter", "ResourceId": name})
	h.ServeOperation(listRec, contracts.Operation{Name: "ListTagsForResource", Protocol: contracts.JSONProtocol11}, listBody)
	var listOut struct {
		TagList []APITag `json:"TagList"`
	}
	json.Unmarshal(listRec.Body.Bytes(), &listOut)
	if len(listOut.TagList) != 1 || listOut.TagList[0].Key != "Keep" {
		t.Fatalf("expected preserved tag, got %+v", listOut.TagList)
	}
}

func seedDemoParams(t *testing.T, h *Handler) {
	t.Helper()
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	for _, body := range []string{
		`{"Name":"/app/demo/api-url","Value":"http://localhost:8080","Type":"String","Overwrite":true}`,
		`{"Name":"/app/demo/env","Value":"local","Type":"String","Overwrite":true}`,
		`{"Name":"/app/demo/nested/x","Value":"deep","Type":"String","Overwrite":true}`,
	} {
		rec := httptest.NewRecorder()
		h.ServeOperation(rec, op, []byte(body))
		if rec.Code != http.StatusOK {
			t.Fatalf("seed: %d %s", rec.Code, rec.Body.String())
		}
	}
}

func TestGetParameters_foundAndInvalid(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	seedDemoParams(t, h)
	op := contracts.Operation{Name: "GetParameters", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	body := `{"Names":["/app/demo/env","/app/demo/api-url","/app/nope"]}`
	h.ServeOperation(rec, op, []byte(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Parameters        []APIParameter `json:"Parameters"`
		InvalidParameters []string       `json:"InvalidParameters"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Parameters) != 2 {
		t.Fatalf("parameters: %+v", out.Parameters)
	}
	if out.Parameters[0].Name != "/app/demo/api-url" || out.Parameters[1].Name != "/app/demo/env" {
		t.Fatalf("order: %+v", out.Parameters)
	}
	if len(out.InvalidParameters) != 1 || out.InvalidParameters[0] != "/app/nope" {
		t.Fatalf("invalid: %v", out.InvalidParameters)
	}
}

func TestGetParameters_tooManyNames(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	names := make([]string, 11)
	for i := range names {
		names[i] = fmt.Sprintf("/n/%d", i)
	}
	raw, _ := json.Marshal(map[string]any{"Names": names})
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "GetParameters", Protocol: contracts.JSONProtocol11}, raw)
	if rec.Header().Get("x-amzn-errortype") != "ValidationException" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestGetParametersByPath_nonRecursive(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	seedDemoParams(t, h)
	op := contracts.Operation{Name: "GetParametersByPath", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Path":"/app/demo","Recursive":false}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Parameters []APIParameter `json:"Parameters"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Parameters) != 2 {
		t.Fatalf("got %d params %+v", len(out.Parameters), out.Parameters)
	}
	for _, p := range out.Parameters {
		if strings.Contains(strings.TrimPrefix(p.Name, "/app/demo/"), "/") {
			t.Fatalf("nested leaked: %s", p.Name)
		}
	}
}

func TestGetParametersByPath_recursive(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	seedDemoParams(t, h)
	op := contracts.Operation{Name: "GetParametersByPath", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Path":"/app/demo","Recursive":true}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Parameters []APIParameter `json:"Parameters"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Parameters) != 3 {
		t.Fatalf("got %d", len(out.Parameters))
	}
}

func TestGetParametersByPath_rootPath(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	seedDemoParams(t, h)
	op := contracts.Operation{Name: "GetParametersByPath", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Path":"/","Recursive":true}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Parameters []APIParameter `json:"Parameters"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Parameters) < 3 {
		t.Fatalf("root path: got %d params", len(out.Parameters))
	}
}

func TestGetParametersByPath_pagination(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	seedDemoParams(t, h)
	op := contracts.Operation{Name: "GetParametersByPath", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Path":"/app/demo","Recursive":true,"MaxResults":2}`))
	var page1 struct {
		Parameters []APIParameter `json:"Parameters"`
		NextToken  string         `json:"NextToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &page1)
	if len(page1.Parameters) != 2 || page1.NextToken == "" {
		t.Fatalf("page1: %+v", page1)
	}

	rec2 := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]any{
		"Path": "/app/demo", "Recursive": true, "MaxResults": 2, "NextToken": page1.NextToken,
	})
	h.ServeOperation(rec2, op, body)
	var page2 struct {
		Parameters []APIParameter `json:"Parameters"`
		NextToken  string         `json:"NextToken"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &page2)
	if len(page2.Parameters) != 1 || page2.NextToken != "" {
		t.Fatalf("page2: %+v", page2)
	}
}

func TestDescribeParameters_nameEquals(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	seedDemoParams(t, h)
	op := contracts.Operation{Name: "DescribeParameters", Protocol: contracts.JSONProtocol11}

	body := `{"ParameterFilters":[{"Key":"Name","Option":"Equals","Values":["/app/demo/env"]}]}`
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Parameters []struct {
			Name     string `json:"Name"`
			Tier     string `json:"Tier"`
			DataType string `json:"DataType"`
		} `json:"Parameters"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Parameters) != 1 || out.Parameters[0].Name != "/app/demo/env" {
		t.Fatalf("got %+v", out.Parameters)
	}
	if out.Parameters[0].Tier != "Standard" || out.Parameters[0].DataType != "text" {
		t.Fatalf("metadata: %+v", out.Parameters[0])
	}
}

func TestGetParametersByPath_invalidNextToken(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, contracts.Operation{Name: "GetParametersByPath", Protocol: contracts.JSONProtocol11},
		[]byte(`{"Path":"/app","NextToken":"not-valid"}`))
	if rec.Header().Get("x-amzn-errortype") != "InvalidNextToken" {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestPutParameter_trimsNameWhitespace(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"Name":" /app/trimmed ","Value":"v","Type":"String","Overwrite":true}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
	}

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11},
		[]byte(`{"Name":"/app/trimmed"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", getRec.Code, getRec.Body.String())
	}
}

func TestPutParameter_parameterTypes(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	getOp := contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}

	cases := []struct {
		name  string
		typ   string
		value string
	}{
		{"/types/stringlist", "StringList", "a,b,c"},
		{"/types/secure", "SecureString", "secret-local"},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{
				"Name": tc.name, "Value": tc.value, "Type": tc.typ, "Overwrite": true,
			})
			rec := httptest.NewRecorder()
			h.ServeOperation(rec, op, body)
			if rec.Code != http.StatusOK {
				t.Fatalf("put %s: %d %s", tc.typ, rec.Code, rec.Body.String())
			}

			getRec := httptest.NewRecorder()
			getBody, _ := json.Marshal(map[string]any{"Name": tc.name, "WithDecryption": true})
			h.ServeOperation(getRec, getOp, getBody)
			if getRec.Code != http.StatusOK {
				t.Fatalf("get %s: %d %s", tc.typ, getRec.Code, getRec.Body.String())
			}
			var out struct {
				Parameter APIParameter `json:"Parameter"`
			}
			if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if out.Parameter.Type != tc.typ || out.Parameter.Value != tc.value {
				t.Fatalf("got %+v want type=%s value=%s", out.Parameter, tc.typ, tc.value)
			}
			if tc.typ == paramTypeSecureString {
				stored, err := h.Store.GetParameter(context.Background(), tc.name)
				if err != nil {
					t.Fatalf("load stored: %v", err)
				}
				if stored.Value == tc.value {
					t.Fatal("expected SecureString stored encrypted at rest")
				}
			}
		})
	}
}

func TestGetParameter_secureStringWithDecryption(t *testing.T) {
	t.Parallel()

	h := testHandler(t)
	putOp := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	getOp := contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}
	name := "/app/secure/decrypt-test"
	plain := "local-secret"

	putRec := httptest.NewRecorder()
	putBody, _ := json.Marshal(map[string]any{
		"Name": name, "Value": plain, "Type": "SecureString", "Overwrite": true,
	})
	h.ServeOperation(putRec, putOp, putBody)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", putRec.Code, putRec.Body.String())
	}

	cipherRec := httptest.NewRecorder()
	cipherBody, _ := json.Marshal(map[string]string{"Name": name})
	h.ServeOperation(cipherRec, getOp, cipherBody)
	if cipherRec.Code != http.StatusOK {
		t.Fatalf("get cipher: %d %s", cipherRec.Code, cipherRec.Body.String())
	}
	var cipherOut struct {
		Parameter APIParameter `json:"Parameter"`
	}
	json.Unmarshal(cipherRec.Body.Bytes(), &cipherOut)
	if cipherOut.Parameter.Value == plain {
		t.Fatal("expected ciphertext without WithDecryption")
	}

	plainRec := httptest.NewRecorder()
	plainBody, _ := json.Marshal(map[string]any{"Name": name, "WithDecryption": true})
	h.ServeOperation(plainRec, getOp, plainBody)
	if plainRec.Code != http.StatusOK {
		t.Fatalf("get plain: %d %s", plainRec.Code, plainRec.Body.String())
	}
	var plainOut struct {
		Parameter APIParameter `json:"Parameter"`
	}
	json.Unmarshal(plainRec.Body.Bytes(), &plainOut)
	if plainOut.Parameter.Value != plain {
		t.Fatalf("got %q want %q", plainOut.Parameter.Value, plain)
	}
}

func TestPutParameter_tierStandardPersisted(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}

	putBody := []byte(`{"Name":"/app/tiered","Value":"v1","Type":"String","Tier":"Standard","Overwrite":true}`)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, putBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PutParameter status=%d body=%s", rec.Code, rec.Body.String())
	}
	var putOut struct {
		Version int64  `json:"Version"`
		Tier    string `json:"Tier"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &putOut); err != nil {
		t.Fatalf("decode put: %v", err)
	}
	if putOut.Tier != "Standard" {
		t.Fatalf("put tier: %+v", putOut)
	}

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}, []byte(`{"Name":"/app/tiered"}`))
	var getOut struct {
		Parameter APIParameter `json:"Parameter"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getOut); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if getOut.Parameter.Tier != "Standard" {
		t.Fatalf("get tier: %+v", getOut.Parameter)
	}
}

func TestPutParameter_acceptsAdvancedTier(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	body := []byte(`{"Name":"/app/advanced","Value":"v1","Type":"String","Tier":"Advanced","Overwrite":true}`)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	getOp := contracts.Operation{Name: "GetParameter", Protocol: contracts.JSONProtocol11}
	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, getOp, []byte(`{"Name":"/app/advanced"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("get expected 200, got %d body=%s", getRec.Code, getRec.Body.String())
	}
	var getOut struct {
		Parameter struct {
			Tier string `json:"Tier"`
		} `json:"Parameter"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getOut); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if getOut.Parameter.Tier != "Advanced" {
		t.Fatalf("expected Advanced tier, got %q", getOut.Parameter.Tier)
	}
}

func TestPutParameter_rejectsInvalidTier(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	body := []byte(`{"Name":"/app/invalid-tier","Value":"v1","Type":"String","Tier":"Ultra","Overwrite":true}`)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPutParameter_rejectsPolicies(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	body := []byte(`{"Name":"/app/policy","Value":"v1","Type":"String","Policies":"[{\"Type\":\"Expiration\",\"Version\":\"1.0\"}]","Overwrite":true}`)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPutParameter_rejectsOversizedStandardValue(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "PutParameter", Protocol: contracts.JSONProtocol11}
	value := strings.Repeat("x", 4097)
	body, err := json.Marshal(map[string]any{
		"Name":      "/app/big",
		"Value":     value,
		"Type":      "String",
		"Overwrite": true,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestValidateParameterName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		wantErr bool
	}{
		{"/app/foo", false},
		{"no-slash", true},
		{"/aws/x", true},
		{"/app/has space", true},
	}
	for _, tc := range cases {
		err := ValidateParameterName(tc.name)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateParameterName(%q) err=%v wantErr=%v", tc.name, err, tc.wantErr)
		}
	}
}
