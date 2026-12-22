package lambda

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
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
	if err := store.EnsureLambdaLayout(nil); err != nil {
		t.Fatalf("EnsureLambdaLayout: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{Region: "us-east-1"}, store, "127.0.0.1", "4566")
	h.SQS = store
	h.DynamoDB = store
	return h
}

// makeZip returns a base64-encoded minimal zip containing one file.
func makeZip(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("index.js")
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	_, _ = io.WriteString(w, "exports.handler = async () => ({ statusCode: 200 });")
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func createFunctionBody(t *testing.T, name string) string {
	t.Helper()
	return fmt.Sprintf(`{
		"FunctionName": %q,
		"Runtime": "nodejs20.x",
		"Handler": "index.handler",
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": %q},
		"Timeout": 3,
		"MemorySize": 128
	}`, name, makeZip(t))
}

func doRequest(h *Handler, method, path, body string) *httptest.ResponseRecorder {
	return doRequestWithHeaders(h, method, path, body, nil)
}

func doRequestWithHeaders(h *Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// --- Handles ---

func TestHandles_lambdaPath(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/2015-03-31/functions", nil)
	if !h.Handles(req) {
		t.Fatal("Handles should be true for /2015-03-31/functions")
	}
}

func TestHandles_nonLambdaPath(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	if h.Handles(req) {
		t.Fatal("Handles should be false for POST /")
	}
}

// --- CreateFunction ---

func TestCreateFunction_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "hello"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.FunctionName != "hello" {
		t.Errorf("FunctionName: got %q want %q", resp.FunctionName, "hello")
	}
	if resp.Runtime != "nodejs20.x" {
		t.Errorf("Runtime: got %q want %q", resp.Runtime, "nodejs20.x")
	}
	if resp.State != "Active" {
		t.Errorf("State: got %q want Active", resp.State)
	}
	if resp.CodeSize == 0 {
		t.Error("CodeSize should be > 0")
	}
	if resp.CodeSha256 == "" {
		t.Error("CodeSha256 should not be empty")
	}
	if !strings.HasPrefix(resp.FunctionArn, "arn:aws:lambda:us-east-1:") {
		t.Errorf("unexpected FunctionArn: %q", resp.FunctionArn)
	}
}

func TestCreateFunction_duplicate(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "dup"))
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "dup"))

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateFunction_missingZip(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := `{"FunctionName":"fn1","Runtime":"nodejs20.x","Handler":"index.handler","Role":"arn:aws:iam::0:role/r","Code":{}}`
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreateFunction_missingFunctionName(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := fmt.Sprintf(`{"Runtime":"nodejs20.x","Handler":"index.handler","Role":"r","Code":{"ZipFile":%q}}`, makeZip(t))
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

// --- ListFunctions ---

func TestListFunctions_empty(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	fns, ok := resp["Functions"].([]any)
	if !ok {
		t.Fatalf("Functions field missing or wrong type: %v", resp)
	}
	if len(fns) != 0 {
		t.Errorf("want 0 functions, got %d", len(fns))
	}
}

func TestListFunctions_afterCreate(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "fn-a"))
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "fn-b"))

	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	fns := resp["Functions"].([]any)
	if len(fns) != 2 {
		t.Errorf("want 2 functions, got %d", len(fns))
	}
}

// --- GetFunction ---

func TestGetFunction_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "my-fn"))
	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions/my-fn", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, ok := resp["Configuration"]; !ok {
		t.Error("response missing Configuration field")
	}
	if _, ok := resp["Code"]; !ok {
		t.Error("response missing Code field")
	}
	code := resp["Code"].(map[string]any)
	if loc, ok := code["Location"].(string); !ok || !strings.Contains(loc, "my-fn") {
		t.Errorf("unexpected Code.Location: %v", code["Location"])
	}
}

func TestGetFunction_notFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions/ghost", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
	var errResp map[string]string
	_ = json.NewDecoder(rec.Body).Decode(&errResp)
	if errResp["__type"] != "ResourceNotFoundException" {
		t.Errorf("__type: got %q want ResourceNotFoundException", errResp["__type"])
	}
}

// --- DeleteFunction ---

func TestDeleteFunction_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "to-del"))
	rec := doRequest(h, http.MethodDelete, "/2015-03-31/functions/to-del", "")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body=%s", rec.Code, rec.Body.String())
	}

	// Verify gone
	rec2 := doRequest(h, http.MethodGet, "/2015-03-31/functions/to-del", "")
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("after delete: status = %d, want 404", rec2.Code)
	}
}

func TestDeleteFunction_notFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := doRequest(h, http.MethodDelete, "/2015-03-31/functions/ghost", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteFunction_removesFromList(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "keep"))
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "remove"))
	doRequest(h, http.MethodDelete, "/2015-03-31/functions/remove", "")

	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions", "")
	var resp map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&resp)
	fns := resp["Functions"].([]any)
	if len(fns) != 1 {
		t.Errorf("want 1 function after delete, got %d", len(fns))
	}
}

// --- Unknown runtime accepted (AC-6) ---

func TestCreateFunction_unknownRuntime(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	body := fmt.Sprintf(`{
		"FunctionName": "cobol-fn",
		"Runtime": "cobol1.0",
		"Handler": "main.handler",
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": %q}
	}`, makeZip(t))
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("unknown runtime should be accepted; status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetFunctionConfiguration_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "cfg-fn"))

	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions/cfg-fn/configuration", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.FunctionName != "cfg-fn" || resp.State != "Active" {
		t.Fatalf("unexpected configuration: %+v", resp)
	}
}

func TestUpdateFunctionConfiguration_envAndTimeout(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "upd-cfg-fn"))

	rec := doRequest(h, http.MethodPut, "/2015-03-31/functions/upd-cfg-fn/configuration",
		`{"Environment":{"Variables":{"GREETING":"updated"}},"Timeout":30,"MemorySize":256}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionConfiguration
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Timeout != 30 || resp.MemorySize != 256 {
		t.Fatalf("timeout/memory: %+v", resp)
	}
	if resp.Environment == nil || resp.Environment.Variables["GREETING"] != "updated" {
		t.Fatalf("environment: %+v", resp.Environment)
	}
	if resp.RevisionId == "" {
		t.Fatal("expected RevisionId")
	}

	rec = doRequest(h, http.MethodGet, "/2015-03-31/functions/upd-cfg-fn/configuration", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if resp.Environment.Variables["GREETING"] != "updated" || resp.Timeout != 30 {
		t.Fatalf("persisted config: %+v", resp)
	}
}

func TestUpdateFunctionConfiguration_notFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := doRequest(h, http.MethodPut, "/2015-03-31/functions/missing-fn/configuration", `{"Timeout":10}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestIsUpdateConfigurationPath(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPut, "/2015-03-31/functions/my-fn/configuration", nil)
	if isUpdateConfigurationPath(req) != "my-fn" {
		t.Fatalf("got %q", isUpdateConfigurationPath(req))
	}
	req = httptest.NewRequest(http.MethodGet, "/2015-03-31/functions/my-fn/configuration", nil)
	if isUpdateConfigurationPath(req) != "" {
		t.Fatalf("GET should not match update path")
	}
}

func TestListVersionsByFunction_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "ver-fn"))

	rec := doRequest(h, http.MethodGet, "/2015-03-31/functions/ver-fn/versions", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Versions []functionVersionItem `json:"Versions"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Versions) != 1 {
		t.Fatalf("expected 1 version, got %d", len(resp.Versions))
	}
	if resp.Versions[0].Version != "$LATEST" {
		t.Fatalf("Version = %q, want $LATEST", resp.Versions[0].Version)
	}
	if resp.Versions[0].LastModified == "" {
		t.Fatal("LastModified should be set")
	}
}
