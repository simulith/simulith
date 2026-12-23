package lambda

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
)

func makeLayerZip(t *testing.T, modulePath, moduleJS string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(modulePath)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write([]byte(moduleJS)); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestListLayers_noTrailingSlash(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	zipB64 := makeLayerZip(t, "nodejs/node_modules/simulith-test-lib/index.js", `module.exports = {};`)
	rec := doRequest(h, http.MethodPost, "/2018-10-31/layers/list-test-layer/versions",
		`{"Content":{"ZipFile":"`+zipB64+`"},"CompatibleRuntimes":["nodejs20.x"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("publish status = %d, body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(h, http.MethodGet, "/2018-10-31/layers", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Layers []struct {
			LayerName string `json:"LayerName"`
		} `json:"Layers"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Layers) != 1 || out.Layers[0].LayerName != "list-test-layer" {
		t.Fatalf("Layers = %+v, want list-test-layer", out.Layers)
	}
}

func TestPublishLayerVersion_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	zipB64 := makeLayerZip(t, "nodejs/node_modules/simulith-test-lib/index.js", `module.exports = { value: 42 };`)
	rec := doRequest(h, http.MethodPost, "/2018-10-31/layers/my-layer/versions",
		`{"Content":{"ZipFile":"`+zipB64+`"},"CompatibleRuntimes":["nodejs20.x"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp layerVersionResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Version != 1 {
		t.Fatalf("Version = %d, want 1", resp.Version)
	}
	if resp.LayerArn == "" {
		t.Fatal("expected LayerArn")
	}
}

func TestInvokeFunction_withLayer(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	layerZip := makeLayerZip(t, "nodejs/node_modules/simulith-test-lib/index.js", `module.exports = { value: 99 };`)
	rec := doRequest(h, http.MethodPost, "/2018-10-31/layers/dep-layer/versions",
		`{"Content":{"ZipFile":"`+layerZip+`"}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("publish layer status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var layerResp layerVersionResponse
	_ = json.NewDecoder(rec.Body).Decode(&layerResp)

	fnZip := makeZipWithJS(t, `const lib = require('simulith-test-lib');
exports.handler = async () => ({ v: lib.value });`)
	body := `{
		"FunctionName": "layer-fn",
		"Runtime": "nodejs20.x",
		"Handler": "index.handler",
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": "` + fnZip + `"},
		"Layers": ["` + layerResp.LayerArn + `"]
	}`
	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions/layer-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload["v"] != float64(99) {
		t.Fatalf("payload: %v", payload)
	}
}

func makePythonLayerZip(t *testing.T, modulePath, py string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(modulePath)
	if err != nil {
		t.Fatalf("zip create: %v", err)
	}
	if _, err := w.Write([]byte(py)); err != nil {
		t.Fatalf("zip write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestInvokeFunction_pythonWithLayer(t *testing.T) {
	if !pythonAvailable() {
		t.Skip("working python3/python not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	layerZip := makePythonLayerZip(t,
		"python/lib/python3.12/site-packages/simulith_test_lib.py",
		"def value():\n    return 88\n",
	)
	rec := doRequest(h, http.MethodPost, "/2018-10-31/layers/py-dep-layer/versions",
		`{"Content":{"ZipFile":"`+layerZip+`"},"CompatibleRuntimes":["python3.12"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("publish layer status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var layerResp layerVersionResponse
	_ = json.NewDecoder(rec.Body).Decode(&layerResp)

	py := `import simulith_test_lib

def lambda_handler(event, context):
    return {"v": simulith_test_lib.value()}
`
	fnZip := makeZipWithPython(t, py, "lambda_function")
	body := `{
		"FunctionName": "py-layer-fn",
		"Runtime": "python3.12",
		"Handler": "lambda_function.lambda_handler",
		"Role": "arn:aws:iam::000000000000:role/r",
		"Code": {"ZipFile": "` + fnZip + `"},
		"Layers": ["` + layerResp.LayerArn + `"]
	}`
	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequest(h, http.MethodPost, "/2015-03-31/functions/py-layer-fn/invocations", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("invoke status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload["v"] != float64(88) {
		t.Fatalf("payload: %v", payload)
	}
}
