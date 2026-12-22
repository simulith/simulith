package lambda

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"
)

func nodeAvailable() bool {
	_, err := exec.LookPath("node")
	return err == nil
}

func pythonAvailable() bool {
	_, err := exec.LookPath("python3")
	return err == nil
}

func goAvailable() bool {
	_, err := exec.LookPath("go")
	return err == nil
}

func javaAvailable() bool {
	_, err := exec.LookPath("java")
	if err != nil {
		return false
	}
	_, err = exec.LookPath("javac")
	return err == nil
}

const javaHandlerSource = `import java.util.HashMap;
import java.util.Map;

public class App {
  public Map<String, Object> handleRequest(Map<String, Object> event) {
    Map<String, Object> out = new HashMap<>();
    out.put("ok", true);
    if (event != null && event.containsKey("key")) {
      out.put("key", event.get("key"));
    }
    return out;
  }
}
`

func makeZipWithJavaHandler(t *testing.T) string {
	t.Helper()
	if !javaAvailable() {
		t.Skip("java/javac not on PATH")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "App.java")
	if err := os.WriteFile(srcPath, []byte(javaHandlerSource), 0o644); err != nil {
		t.Fatalf("write App.java: %v", err)
	}
	classDir := filepath.Join(dir, "classes")
	if err := os.MkdirAll(classDir, 0o755); err != nil {
		t.Fatalf("mkdir classes: %v", err)
	}
	cmd := exec.Command("javac", "-d", classDir, srcPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	classFiles, _ := filepath.Glob(filepath.Join(classDir, "*.class"))
	for _, cf := range classFiles {
		name := filepath.Base(cf)
		data, err := os.ReadFile(cf)
		if err != nil {
			t.Fatalf("read class: %v", err)
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

const bootstrapMainGo = `package main

import (
	"encoding/json"
	"os"
)

func main() {
	var event map[string]any
	_ = json.NewDecoder(os.Stdin).Decode(&event)
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"echoed": event})
}
`

func makeZipWithBootstrap(t *testing.T) string {
	t.Helper()
	if !goAvailable() {
		t.Skip("go not on PATH")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(srcPath, []byte(bootstrapMainGo), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	bootstrapName := "bootstrap"
	if goruntime.GOOS == "windows" {
		bootstrapName = "bootstrap.exe"
	}
	bootstrapPath := filepath.Join(dir, bootstrapName)
	cmd := exec.Command("go", "build", "-o", bootstrapPath, srcPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build bootstrap: %v\n%s", err, out)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(bootstrapName)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	bin, err := os.ReadFile(bootstrapPath)
	if err != nil {
		t.Fatalf("read bootstrap: %v", err)
	}
	if _, err := w.Write(bin); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func makeZipWithJS(t *testing.T, js string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("index.js")
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := ioWriteString(w, js); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func ioWriteString(w interface{ Write([]byte) (int, error) }, s string) (int, error) {
	return w.Write([]byte(s))
}

func makeZipWithPython(t *testing.T, py string, moduleName string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(moduleName + ".py")
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := ioWriteString(w, py); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func createFunctionWithZip(t *testing.T, h *Handler, name, runtime, handler, zipB64 string) {
	t.Helper()
	body := fmt.Sprintf(`{
		"FunctionName": %q,
		"Runtime": %q,
		"Handler": %q,
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": %q},
		"Timeout": 3,
		"MemorySize": 128
	}`, name, runtime, handler, zipB64)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestInvokeFunction_node_success(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async (event) => ({ echoed: event });`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "echo-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/echo-fn/invocations", `{"msg":"hi"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get(headerFunctionError) != "" {
		t.Fatalf("unexpected function error: %s body=%s", rec.Header().Get(headerFunctionError), rec.Body.String())
	}
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	echoed, ok := payload["echoed"].(map[string]any)
	if !ok || echoed["msg"] != "hi" {
		t.Fatalf("unexpected payload: %v", payload)
	}
}

func TestInvokeFunction_node_env(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async () => ({ greeting: process.env.GREETING });`
	zipB64 := makeZipWithJS(t, js)
	body := fmt.Sprintf(`{
		"FunctionName": "env-fn",
		"Runtime": "nodejs20.x",
		"Handler": "index.handler",
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": %q},
		"Environment": {"Variables": {"GREETING": "hello-local"}},
		"Timeout": 3
	}`, zipB64)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}

	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions/env-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&payload)
	if payload["greeting"] != "hello-local" {
		t.Fatalf("greeting: got %v", payload["greeting"])
	}
}

func TestUpdateFunctionConfiguration_envReflectsOnInvoke(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async () => ({ greeting: process.env.GREETING || "unset" });`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "cfg-env-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequest(h, http.MethodPut, "/2015-03-31/functions/cfg-env-fn/configuration",
		`{"Environment":{"Variables":{"GREETING":"after-update"}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions/cfg-env-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&payload)
	if payload["greeting"] != "after-update" {
		t.Fatalf("greeting after config update: got %v", payload["greeting"])
	}
}

func TestInvokeFunction_node_timeout(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async () => {
  await new Promise((r) => setTimeout(r, 5000));
  return { done: true };
};`
	zipB64 := makeZipWithJS(t, js)
	body := fmt.Sprintf(`{
		"FunctionName": "slow-fn",
		"Runtime": "nodejs20.x",
		"Handler": "index.handler",
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": %q},
		"Timeout": 1
	}`, zipB64)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}

	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions/slow-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get(headerFunctionError) != "Unhandled" {
		t.Fatalf("want Unhandled error header, got %q", rec.Header().Get(headerFunctionError))
	}
	var payload map[string]string
	_ = json.NewDecoder(rec.Body).Decode(&payload)
	if !strings.Contains(payload["errorMessage"], "timed out") {
		t.Fatalf("unexpected error payload: %v", payload)
	}
}

func TestInvokeFunction_python_success(t *testing.T) {
	if !pythonAvailable() {
		t.Skip("python3 not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	py := `def lambda_handler(event, context):
    return {"n": event.get("n", 0) + 1}
`
	zipB64 := makeZipWithPython(t, py, "lambda_function")
	createFunctionWithZip(t, h, "py-fn", "python3.12", "lambda_function.lambda_handler", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/py-fn/invocations", `{"n": 41}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&payload)
	if payload["n"] != float64(42) {
		t.Fatalf("payload: %v", payload)
	}
}

func TestInvokeFunction_java_success(t *testing.T) {
	if !javaAvailable() {
		t.Skip("java/javac not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	zipB64 := makeZipWithJavaHandler(t)
	createFunctionWithZip(t, h, "java-fn", "java17", "App::handleRequest", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/java-fn/invocations", `{"key":"val"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload["ok"] != true {
		t.Fatalf("payload ok: %v", payload)
	}
	if payload["key"] != "val" {
		t.Fatalf("payload key: %v", payload["key"])
	}
}

func TestInvokeFunction_java_invalidHandler(t *testing.T) {
	if !javaAvailable() {
		t.Skip("java/javac not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	zipB64 := makeZipWithJavaHandler(t)
	createFunctionWithZip(t, h, "java-bad-fn", "java11", "App.handleRequest", zipB64)
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/java-bad-fn/invocations", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestInvokeFunction_provided_bootstrap_success(t *testing.T) {
	if !goAvailable() {
		t.Skip("go not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	zipB64 := makeZipWithBootstrap(t)
	createFunctionWithZip(t, h, "go-fn", "provided.al2023", "bootstrap", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/go-fn/invocations", `{"msg":"hi"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get(headerFunctionError) != "" {
		t.Fatalf("unexpected function error: %s body=%s", rec.Header().Get(headerFunctionError), rec.Body.String())
	}
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	echoed, ok := payload["echoed"].(map[string]any)
	if !ok || echoed["msg"] != "hi" {
		t.Fatalf("unexpected payload: %v", payload)
	}
}

func TestInvokeFunction_provided_missingBootstrap(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createFunctionWithZip(t, h, "no-bootstrap-fn", "provided.al2", "bootstrap", makeZip(t))
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/no-bootstrap-fn/invocations", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestInvokeFunction_notFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/ghost/invocations", `{}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestInvokeFunction_unsupportedRuntime(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createFunctionWithZip(t, h, "cobol-fn", "ruby2.7", "main.handler", makeZip(t))
	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/cobol-fn/invocations", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateFunctionCode_changesInvokeResult(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	v1 := makeZipWithJS(t, `exports.handler = async () => ({ v: 1 });`)
	createFunctionWithZip(t, h, "upd-fn", "nodejs20.x", "index.handler", v1)

	v2 := makeZipWithJS(t, `exports.handler = async () => ({ v: 2 });`)
	updateBody := fmt.Sprintf(`{"ZipFile": %q}`, v2)
	rec := doRequest(h, http.MethodPut, "/2015-03-31/functions/upd-fn/code", updateBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions/upd-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&payload)
	if payload["v"] != float64(2) {
		t.Fatalf("payload after update: %v", payload)
	}
}

func TestInvokeFunction_nodejs_asyncReturn(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async () => ({ via: "async" });`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "async-return-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/async-return-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if out["via"] != "async" {
		t.Fatalf("unexpected payload %#v", out)
	}
}

func TestInvokeFunction_nodejs_callbackStyle(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async (event, context, callback) => {
  return callback(null, { statusCode: 200, body: JSON.stringify({ via: "callback" }) });
};`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "callback-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequest(h, http.MethodPost, "/2015-03-31/functions/callback-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		StatusCode int    `json:"statusCode"`
		Body       string `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if out.StatusCode != 200 || !strings.Contains(out.Body, "callback") {
		t.Fatalf("unexpected payload: %+v", out)
	}
}

func TestInvokeFunction_event_async(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	marker := filepath.Join(t.TempDir(), "async-done.txt")
	js := fmt.Sprintf(`exports.handler = async () => {
  require('fs').writeFileSync(%q, 'ok');
  return { done: true };
};`, marker)
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "async-fn", "nodejs20.x", "index.handler", zipB64)

	rec := doRequestWithHeaders(h, http.MethodPost, "/2015-03-31/functions/async-fn/invocations", `{}`, map[string]string{
		headerInvocationType: invocationTypeEvent,
	})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get(headerExecutedVersion) != "$LATEST" {
		t.Fatalf("missing executed version header")
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("async handler did not complete within timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestIsInvokePath(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPost, "/2015-03-31/functions/my-fn/invocations", nil)
	if isInvokePath(req) != "my-fn" {
		t.Fatalf("got %q", isInvokePath(req))
	}
	req2 := httptest.NewRequest(http.MethodGet, "/2015-03-31/functions/my-fn/invocations", nil)
	if isInvokePath(req2) != "" {
		t.Fatal("GET should not match invoke path")
	}
}

func TestResolveNodeHandlerModule(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "handler.js"), []byte("exports.fn = () => ({})"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveNodeHandlerModule(workDir, "functions/officeByTenant/handler"); got != "handler" {
		t.Fatalf("flattened package: got %q want handler", got)
	}
	if got := resolveNodeHandlerModule(workDir, "handler"); got != "handler" {
		t.Fatalf("root handler: got %q want handler", got)
	}
	if err := os.MkdirAll(filepath.Join(workDir, "functions", "officeByTenant"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "functions", "officeByTenant", "handler.js"), []byte("exports.fn = () => ({})"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveNodeHandlerModule(workDir, "functions/officeByTenant/handler"); got != "functions/officeByTenant/handler" {
		t.Fatalf("nested handler: got %q want functions/officeByTenant/handler", got)
	}
}
