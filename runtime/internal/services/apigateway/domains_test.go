package apigateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestV2DomainName_andApiMapping(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createRec := doRequest(h, http.MethodPost, "/v2/domainnames", `{
		"DomainName": "api.demo.simulith.local",
		"DomainNameConfigurations": [{
			"CertificateArn": "arn:aws:acm:us-east-1:000000000000:certificate/test",
			"EndpointType": "REGIONAL",
			"SecurityPolicy": "TLS_1_2"
		}]
	}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create domain: %d %s", createRec.Code, createRec.Body.String())
	}

	getRec := doRequest(h, http.MethodGet, "/v2/domainnames/api.demo.simulith.local", "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("get domain: %d %s", getRec.Code, getRec.Body.String())
	}
	var domainResp map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &domainResp); err != nil {
		t.Fatalf("decode domain: %v", err)
	}
	if domainResp["DomainName"] != "api.demo.simulith.local" {
		t.Fatalf("domain=%v", domainResp["DomainName"])
	}

	missingRec := doRequest(h, http.MethodGet, "/v2/domainnames/missing.example.com", "")
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("missing domain: %d %s", missingRec.Code, missingRec.Body.String())
	}

	mapRec := doRequest(h, http.MethodPost, "/v2/domainnames/api.demo.simulith.local/apimappings", `{
		"ApiId": "abc123",
		"ApiMappingKey": "api",
		"Stage": "dev"
	}`)
	if mapRec.Code != http.StatusCreated {
		t.Fatalf("create mapping: %d %s", mapRec.Code, mapRec.Body.String())
	}
	var mapping map[string]any
	if err := json.Unmarshal(mapRec.Body.Bytes(), &mapping); err != nil {
		t.Fatalf("decode mapping: %v", err)
	}
	apiMappingID, _ := mapping["ApiMappingId"].(string)
	if apiMappingID == "" {
		t.Fatalf("mapping=%v", mapping)
	}

	listRec := doRequest(h, http.MethodGet, "/v2/domainnames/api.demo.simulith.local/apimappings", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("list mappings: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Items []map[string]any `json:"Items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Items) != 1 || listResp.Items[0]["ApiId"] != "abc123" {
		t.Fatalf("items=%v", listResp.Items)
	}

	delMapRec := doRequest(h, http.MethodDelete, "/v2/domainnames/api.demo.simulith.local/apimappings/"+apiMappingID, "")
	if delMapRec.Code != http.StatusNoContent {
		t.Fatalf("delete mapping: %d %s", delMapRec.Code, delMapRec.Body.String())
	}

	delRec := doRequest(h, http.MethodDelete, "/v2/domainnames/api.demo.simulith.local", "")
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete domain: %d %s", delRec.Code, delRec.Body.String())
	}
}

func TestV1DomainName_andBasePathMapping(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createRec := doRequest(h, http.MethodPost, "/domainnames", `{
		"domainName": "api.example.com",
		"certificateArn": "arn:aws:acm:us-east-1:000000000000:certificate/edge",
		"endpointConfiguration": {"types": ["EDGE"]},
		"securityPolicy": "TLS_1_2"
	}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create v1 domain: %d %s", createRec.Code, createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "cloudfront.net") {
		t.Fatalf("expected distribution domain: %s", createRec.Body.String())
	}

	mapRec := doRequest(h, http.MethodPost, "/domainnames/api.example.com/basepathmappings", `{
		"basePath": "api",
		"restApiId": "rest123",
		"stage": "dev"
	}`)
	if mapRec.Code != http.StatusCreated {
		t.Fatalf("create base path mapping: %d %s", mapRec.Code, mapRec.Body.String())
	}

	listRec := doRequest(h, http.MethodGet, "/domainnames/api.example.com/basepathmappings", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("list base path mappings: %d %s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "rest123") {
		t.Fatalf("list body=%s", listRec.Body.String())
	}

	listDomainsRec := doRequest(h, http.MethodGet, "/domainnames", "")
	if listDomainsRec.Code != http.StatusOK {
		t.Fatalf("list domain names: %d %s", listDomainsRec.Code, listDomainsRec.Body.String())
	}
	if !strings.Contains(listDomainsRec.Body.String(), "api.example.com") {
		t.Fatalf("list domains body=%s", listDomainsRec.Body.String())
	}
}

func TestGetDomainNames_v2List(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	createRec := doRequest(h, http.MethodPost, "/v2/domainnames", `{
		"DomainName": "list.example.com",
		"DomainNameConfigurations": [{
			"CertificateArn": "arn:aws:acm:us-east-1:000000000000:certificate/test",
			"EndpointType": "REGIONAL",
			"SecurityPolicy": "TLS_1_2"
		}]
	}`)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create domain: %d %s", createRec.Code, createRec.Body.String())
	}

	listRec := doRequest(h, http.MethodGet, "/v2/domainnames", "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("list v2 domain names: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Items []map[string]any `json:"Items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Items) != 1 || listResp.Items[0]["DomainName"] != "list.example.com" {
		t.Fatalf("items=%v", listResp.Items)
	}
}

func TestCustomDomainInvoke_routesByHostAndBasePath(t *testing.T) {
	t.Parallel()
	h, store, apiID, stageName := setupProxyAPI(t)
	stub := &stubLambda{resp: []byte(`{"statusCode":200,"body":"via-domain"}`)}
	h.Lambda = stub

	doRequest(h, http.MethodPost, "/v2/domainnames", `{
		"DomainName": "api.demo.simulith.local",
		"DomainNameConfigurations": [{
			"CertificateArn": "arn:aws:acm:us-east-1:000000000000:certificate/test",
			"EndpointType": "REGIONAL",
			"SecurityPolicy": "TLS_1_2"
		}]
	}`)
	mapRec := doRequest(h, http.MethodPost, "/v2/domainnames/api.demo.simulith.local/apimappings", `{
		"ApiId": "`+apiID+`",
		"ApiMappingKey": "api",
		"Stage": "`+stageName+`"
	}`)
	if mapRec.Code != http.StatusCreated {
		t.Fatalf("create mapping: %d %s", mapRec.Code, mapRec.Body.String())
	}

	id, stage, path, ok := store.LookupDomainInvoke(context.Background(), "api.demo.simulith.local", "/api/hello")
	if !ok || id != apiID || stage != stageName || path != "/hello" {
		t.Fatalf("lookup=%q %q %q ok=%v", id, stage, path, ok)
	}

	rec := doRequestHeaders(h, http.MethodGet, "/api/hello", "", map[string]string{
		"Host": "api.demo.simulith.local",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("custom domain invoke: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "via-domain" {
		t.Fatalf("body=%q", rec.Body.String())
	}
	if stub.lastEvent == nil {
		t.Fatal("expected lambda invoke")
	}
	var ev proxyIntegrationEvent
	if err := json.Unmarshal(stub.lastEvent, &ev); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	if ev.Path != "/hello" {
		t.Fatalf("stripped path=%q", ev.Path)
	}
	_ = store
}

func TestLookupDomainInvoke_unit(t *testing.T) {
	t.Parallel()
	store := openTestStore(t)
	ctx := context.Background()
	_ = store.PutDomainName(ctx, state.APIGatewayDomainName{
		DomainName:       "api.example.com",
		EndpointType:     "REGIONAL",
		DomainNameStatus: "AVAILABLE",
	})
	_ = store.CreateAPIMapping(ctx, state.APIGatewayApiMapping{
		APIMappingID:  "map1",
		DomainName:    "api.example.com",
		APIID:         "rest99",
		APIMappingKey: "api",
		Stage:         "dev",
	})
	id, stage, path, ok := store.LookupDomainInvoke(ctx, "api.example.com", "/api/users")
	if !ok || id != "rest99" || stage != "dev" || path != "/users" {
		t.Fatalf("lookup=%q %q %q ok=%v", id, stage, path, ok)
	}
}
