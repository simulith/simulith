package apigateway

import (
	"encoding/json"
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
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	return NewHandler(nil, config.Auth{Region: "us-east-1"}, openTestStore(t))
}

func doRequest(h *Handler, method, path, body string) *httptest.ResponseRecorder {
	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandles_restApisPath(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/restapis", nil)
	if !h.Handles(req) {
		t.Fatal("Handles should be true for /restapis")
	}
}

func TestCreateGetListDeleteRestAPI(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createRec := doRequest(h, http.MethodPost, "/restapis", `{"name":"my-api","description":"demo"}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", createRec.Code, createRec.Body.String())
	}
	var created restAPIResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" || created.Name != "my-api" || created.Description != "demo" {
		t.Fatalf("unexpected create body: %+v", created)
	}
	if created.APIKeySource != "HEADER" || len(created.EndpointConfiguration.Types) != 1 {
		t.Fatalf("missing defaults: %+v", created)
	}
	if created.RootResourceID == "" {
		t.Fatal("expected rootResourceId in create response")
	}

	listRec := doRequest(h, http.MethodGet, "/restapis", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d", listRec.Code)
	}
	var list getRestAPIsResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Item) != 1 || list.Item[0].ID != created.ID {
		t.Fatalf("list = %+v", list)
	}

	getRec := doRequest(h, http.MethodGet, "/restapis/"+created.ID, "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d body=%s", getRec.Code, getRec.Body.String())
	}

	deleteRec := doRequest(h, http.MethodDelete, "/restapis/"+created.ID, "")
	if deleteRec.Code != http.StatusAccepted {
		t.Fatalf("delete status = %d body=%s", deleteRec.Code, deleteRec.Body.String())
	}

	missingRec := doRequest(h, http.MethodGet, "/restapis/"+created.ID, "")
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("get missing status = %d body=%s", missingRec.Code, missingRec.Body.String())
	}
}

func TestCreateRestAPI_requiresName(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := doRequest(h, http.MethodPost, "/restapis", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetRestAPI_notFound(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	rec := doRequest(h, http.MethodGet, "/restapis/unknown123", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLambdaProxyIntegrationFlow(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createRec := doRequest(h, http.MethodPost, "/restapis", `{"name":"proxy-api"}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", createRec.Code, createRec.Body.String())
	}
	var api restAPIResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &api); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if api.RootResourceID == "" {
		t.Fatal("missing rootResourceId")
	}

	resourceRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/resources",
		`{"parentId":"`+api.RootResourceID+`","pathPart":"{proxy+}"}`)
	if resourceRec.Code != http.StatusCreated {
		t.Fatalf("create resource status = %d body=%s", resourceRec.Code, resourceRec.Body.String())
	}
	var resource resourceResponse
	if err := json.Unmarshal(resourceRec.Body.Bytes(), &resource); err != nil {
		t.Fatalf("decode resource: %v", err)
	}
	if resource.Path != "/{proxy+}" {
		t.Fatalf("resource path = %q", resource.Path)
	}

	methodRec := doRequest(h, http.MethodPut,
		"/restapis/"+api.ID+"/resources/"+resource.ID+"/methods/ANY",
		`{"authorizationType":"NONE","apiKeyRequired":false}`)
	if methodRec.Code != http.StatusCreated {
		t.Fatalf("put method status = %d body=%s", methodRec.Code, methodRec.Body.String())
	}

	lambdaURI := "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:demo/invocations"
	integrationRec := doRequest(h, http.MethodPut,
		"/restapis/"+api.ID+"/resources/"+resource.ID+"/methods/ANY/integration",
		`{"type":"AWS_PROXY","integrationHttpMethod":"POST","uri":"`+lambdaURI+`"}`)
	if integrationRec.Code != http.StatusCreated {
		t.Fatalf("put integration status = %d body=%s", integrationRec.Code, integrationRec.Body.String())
	}
	var integration integrationResponse
	if err := json.Unmarshal(integrationRec.Body.Bytes(), &integration); err != nil {
		t.Fatalf("decode integration: %v", err)
	}
	if integration.Type != "AWS_PROXY" || integration.URI != lambdaURI {
		t.Fatalf("integration = %+v", integration)
	}
}

func TestGetResourcesIncludesRoot(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	createRec := doRequest(h, http.MethodPost, "/restapis", `{"name":"x"}`)
	var api restAPIResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &api)

	rec := doRequest(h, http.MethodGet, "/restapis/"+api.ID+"/resources", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET resources status = %d body = %s", rec.Code, rec.Body.String())
	}
	var resp getResourcesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resources: %v", err)
	}
	if len(resp.Items) == 0 || resp.Items[0].ID != api.RootResourceID {
		t.Fatalf("resources = %+v root = %s", resp.Items, api.RootResourceID)
	}
}
