package lambda

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateFunctionURL_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "url-fn"))

	rec := doRequest(h, http.MethodPost, "/2021-10-31/functions/url-fn/url", `{"AuthType":"NONE"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionURLConfigResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(resp.FunctionURL, "/2021-10-31/functions/url-fn/url") {
		t.Fatalf("unexpected FunctionUrl: %q", resp.FunctionURL)
	}
	if resp.AuthType != functionURLAuthNone {
		t.Fatalf("AuthType = %q, want NONE", resp.AuthType)
	}
}

func TestGetFunctionURL_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "get-url-fn"))
	doRequest(h, http.MethodPost, "/2021-10-31/functions/get-url-fn/url", `{"AuthType":"NONE"}`)

	rec := doRequestWithHeaders(h, http.MethodGet, "/2021-10-31/functions/get-url-fn/url", "", map[string]string{
		"Authorization": "AWS4-HMAC-SHA256 management",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp functionURLConfigResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.FunctionArn == "" || resp.FunctionURL == "" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestDeleteFunctionURL_success(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "del-url-fn"))
	doRequest(h, http.MethodPost, "/2021-10-31/functions/del-url-fn/url", `{"AuthType":"NONE"}`)

	rec := doRequest(h, http.MethodDelete, "/2021-10-31/functions/del-url-fn/url", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body=%s", rec.Code, rec.Body.String())
	}

	rec = doRequestWithHeaders(h, http.MethodGet, "/2021-10-31/functions/del-url-fn/url", "", map[string]string{
		"Authorization": "AWS4-HMAC-SHA256 management",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("after delete status = %d, want 404", rec.Code)
	}
}

func TestInvokeFunctionURL_success(t *testing.T) {
	if !nodeAvailable() {
		t.Skip("node not on PATH")
	}
	t.Parallel()
	h := newTestHandler(t)

	js := `exports.handler = async (event) => ({ via: "url", event });`
	zipB64 := makeZipWithJS(t, js)
	createFunctionWithZip(t, h, "invoke-url-fn", "nodejs20.x", "index.handler", zipB64)
	doRequest(h, http.MethodPost, "/2021-10-31/functions/invoke-url-fn/url", `{"AuthType":"NONE"}`)

	rec := doRequest(h, http.MethodPost, "/2021-10-31/functions/invoke-url-fn/url", `{"k":"v"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload["via"] != "url" {
		t.Fatalf("unexpected payload: %v", payload)
	}
}

func TestInvokeFunctionURL_notConfigured(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	doRequest(h, http.MethodPost, "/2015-03-31/functions", createFunctionBody(t, "no-url-fn"))

	rec := doRequest(h, http.MethodPost, "/2021-10-31/functions/no-url-fn/url", `{}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestFunctionURLPathName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path string
		want string
	}{
		{"/2021-10-31/functions/my-fn/url", "my-fn"},
		{"/2021-10-31/functions/my-fn/url/", "my-fn"},
		{"/2015-03-31/functions/my-fn/invocations", ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, tc.path, nil)
		if got := functionURLPathName(req); got != tc.want {
			t.Fatalf("path %q: got %q want %q", tc.path, got, tc.want)
		}
	}
}

func TestHandles_functionURLPath(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/2021-10-31/functions/demo/url", nil)
	if !h.Handles(req) {
		t.Fatal("Handles should be true for function URL path")
	}
}
