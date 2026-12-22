package apigateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestMatchResourcePath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		template  string
		req       string
		wantOK    bool
		wantExact bool
		proxy     string
		wantParam map[string]string
	}{
		{"/", "/", true, true, "", nil},
		{"/pets", "/pets", true, true, "", nil},
		{"/pets", "/dogs", false, false, "", nil},
		{"/{proxy+}", "/hello", true, false, "hello", nil},
		{"/{proxy+}", "/a/b", true, false, "a/b", nil},
		{"/{proxy+}", "/", false, false, "", nil},
		{"/tenants/{tenantId}/offices", "/tenants/demo-main/offices", true, false, "", map[string]string{"tenantId": "demo-main"}},
		{"/tenants/{tenantId}/offices/{officeId}", "/tenants/demo-main/offices/o1", true, false, "", map[string]string{"tenantId": "demo-main", "officeId": "o1"}},
		{"/tenants/{tenantId}/offices", "/tenants/demo-main/offices/extra", false, false, "", nil},
	}
	for _, tc := range cases {
		params, exact, ok := matchResourcePath(tc.template, tc.req)
		if ok != tc.wantOK {
			t.Fatalf("%q vs %q: ok=%v want %v", tc.template, tc.req, ok, tc.wantOK)
		}
		if ok && exact != tc.wantExact {
			t.Fatalf("%q vs %q: exact=%v want %v", tc.template, tc.req, exact, tc.wantExact)
		}
		if ok && tc.proxy != "" && params["proxy"] != tc.proxy {
			t.Fatalf("proxy = %q want %q", params["proxy"], tc.proxy)
		}
		if ok && tc.wantParam != nil {
			for k, v := range tc.wantParam {
				if params[k] != v {
					t.Fatalf("%q vs %q: param %q=%q want %q", tc.template, tc.req, k, params[k], v)
				}
			}
		}
	}
}

func TestFunctionNameFromIntegrationURI(t *testing.T) {
	t.Parallel()
	uri := "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:demo-fn/invocations"
	name, err := functionNameFromIntegrationURI(uri)
	if err != nil || name != "demo-fn" {
		t.Fatalf("name=%q err=%v", name, err)
	}
}

type stubLambda struct {
	lastEvent []byte
	resp      []byte
}

func (s *stubLambda) InvokeSync(_ context.Context, _ string, event []byte) ([]byte, string, error) {
	s.lastEvent = append([]byte(nil), event...)
	return s.resp, "", nil
}

func TestBuildProxyEvent_lowercaseHeaders(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodPost, "/api/authentications", nil)
	req.Header.Set("X-Tenant-Id", "DEMO")
	req.Header.Set("Content-Type", "application/json")

	ev := buildProxyEvent(req, "/{proxy+}", "/api/authentications", http.MethodPost, nil, nil)
	if ev.Headers["x-tenant-id"] != "DEMO" {
		t.Fatalf("x-tenant-id=%q want DEMO", ev.Headers["x-tenant-id"])
	}
	if ev.Headers["content-type"] != "application/json" {
		t.Fatalf("content-type=%q want application/json", ev.Headers["content-type"])
	}
	if _, ok := ev.Headers["X-Tenant-Id"]; ok {
		t.Fatal("expected canonical header keys to be lowercased")
	}
}

func TestInvokeUserRequest_proxyIntegration(t *testing.T) {
	t.Parallel()
	h, store, apiID, stageName := setupProxyAPI(t)
	stub := &stubLambda{resp: []byte(`{"statusCode":200,"headers":{"Content-Type":"text/plain"},"body":"ok"}`)}
	h.Lambda = stub

	rec := doRequest(h, http.MethodGet, "/restapis/"+apiID+"/"+stageName+"/_user_request_/hello", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body=%q", rec.Body.String())
	}
	if stub.lastEvent == nil {
		t.Fatal("expected lambda invoke")
	}
	var ev proxyIntegrationEvent
	if err := json.Unmarshal(stub.lastEvent, &ev); err != nil {
		t.Fatalf("event decode: %v", err)
	}
	if ev.Path != "/hello" || ev.HTTPMethod != "GET" {
		t.Fatalf("event=%+v", ev)
	}
	_ = store
}

func setupProxyAPI(t *testing.T) (*Handler, *state.SQLiteStore, string, string) {
	t.Helper()
	store := openTestStore(t)
	h := newTestHandler(t)
	h.Store = store

	createRec := doRequest(h, http.MethodPost, "/restapis", `{"name":"invoke-api"}`)
	var api restAPIResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &api)

	resourceRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/resources",
		`{"parentId":"`+api.RootResourceID+`","pathPart":"{proxy+}"}`)
	var resource resourceResponse
	_ = json.Unmarshal(resourceRec.Body.Bytes(), &resource)

	doRequest(h, http.MethodPut, "/restapis/"+api.ID+"/resources/"+resource.ID+"/methods/ANY",
		`{"authorizationType":"NONE"}`)
	lambdaURI := "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:echo/invocations"
	doRequest(h, http.MethodPut, "/restapis/"+api.ID+"/resources/"+resource.ID+"/methods/ANY/integration",
		`{"type":"AWS_PROXY","integrationHttpMethod":"POST","uri":"`+lambdaURI+`"}`)

	depRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/deployments", `{}`)
	var dep deploymentResponse
	_ = json.Unmarshal(depRec.Body.Bytes(), &dep)

	stageRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/stages",
		`{"stageName":"dev","deploymentId":"`+dep.ID+`"}`)
	if stageRec.Code != http.StatusCreated {
		t.Fatalf("create stage: %d %s", stageRec.Code, stageRec.Body.String())
	}
	return h, store, api.ID, "dev"
}
