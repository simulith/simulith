package apigateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type authorizerLambdaStub struct {
	lastEvent []byte
	resp      []byte
	fnErr     string
	invokeErr error
}

func (s *authorizerLambdaStub) InvokeSync(_ context.Context, fn string, event []byte) ([]byte, string, error) {
	if s.invokeErr != nil {
		return nil, "", s.invokeErr
	}
	if fn == "auth-fn" {
		s.lastEvent = append([]byte(nil), event...)
		return s.resp, s.fnErr, nil
	}
	return []byte(`{"statusCode":200,"body":"ok"}`), "", nil
}

func doRequestHeaders(h *Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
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
		if strings.EqualFold(k, "Host") {
			req.Host = v
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreateAuthorizer_andGet(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	createRec := doRequest(h, http.MethodPost, "/restapis", `{"name":"auth-api"}`)
	var api restAPIResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &api)

	lambdaURI := "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:auth-fn/invocations"
	createAuthRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/authorizers",
		`{"name":"auth","type":"REQUEST","authorizerUri":"`+lambdaURI+`","identitySource":"method.request.header.Authorization"}`)
	if createAuthRec.Code != http.StatusCreated {
		t.Fatalf("create authorizer: %d %s", createAuthRec.Code, createAuthRec.Body.String())
	}
	var auth authorizerResponse
	if err := json.Unmarshal(createAuthRec.Body.Bytes(), &auth); err != nil {
		t.Fatalf("decode authorizer: %v", err)
	}
	if auth.ID == "" || auth.Type != "REQUEST" {
		t.Fatalf("authorizer=%+v", auth)
	}

	getRec := doRequest(h, http.MethodGet, "/restapis/"+api.ID+"/authorizers/"+auth.ID, "")
	if getRec.Code != http.StatusOK {
		t.Fatalf("get authorizer: %d %s", getRec.Code, getRec.Body.String())
	}
}

func TestInvokeUserRequest_authorizerAllowAndDeny(t *testing.T) {
	t.Parallel()
	h, stub, apiID, stageName := setupAuthorizedProxyAPI(t)

	t.Run("allow", func(t *testing.T) {
		stub.resp = []byte(`{"isAuthorized":true,"context":{"userId":"u1"}}`)
		stub.lastEvent = nil
		rec := doRequestHeaders(h, http.MethodGet, "/restapis/"+apiID+"/"+stageName+"/_user_request_/hello", "",
			map[string]string{"Authorization": "Bearer token"})
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if stub.lastEvent == nil {
			t.Fatal("expected authorizer invoke")
		}
	})

	t.Run("deny", func(t *testing.T) {
		stub.resp = []byte(`{"isAuthorized":false}`)
		rec := doRequestHeaders(h, http.MethodGet, "/restapis/"+apiID+"/"+stageName+"/_user_request_/hello", "",
			map[string]string{"Authorization": "Bearer bad"})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec.Body.String() != `{"message":"Unauthorized"}` {
			t.Fatalf("body=%q", rec.Body.String())
		}
	})
}

func setupAuthorizedProxyAPI(t *testing.T) (*Handler, *authorizerLambdaStub, string, string) {
	t.Helper()
	store := openTestStore(t)
	h := newTestHandler(t)
	h.Store = store
	stub := &authorizerLambdaStub{}
	h.Lambda = stub

	createRec := doRequest(h, http.MethodPost, "/restapis", `{"name":"invoke-api"}`)
	var api restAPIResponse
	_ = json.Unmarshal(createRec.Body.Bytes(), &api)

	resourceRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/resources",
		`{"parentId":"`+api.RootResourceID+`","pathPart":"{proxy+}"}`)
	var resource resourceResponse
	_ = json.Unmarshal(resourceRec.Body.Bytes(), &resource)

	authURI := "arn:aws:apigateway:us-east-1:lambda:path/2015-03-31/functions/arn:aws:lambda:us-east-1:123456789012:function:auth-fn/invocations"
	authRec := doRequest(h, http.MethodPost, "/restapis/"+api.ID+"/authorizers",
		`{"name":"auth","type":"REQUEST","authorizerUri":"`+authURI+`"}`)
	var auth authorizerResponse
	_ = json.Unmarshal(authRec.Body.Bytes(), &auth)

	methodRec := doRequest(h, http.MethodPut, "/restapis/"+api.ID+"/resources/"+resource.ID+"/methods/ANY",
		`{"authorizationType":"CUSTOM","authorizerId":"`+auth.ID+`"}`)
	if methodRec.Code != http.StatusCreated {
		t.Fatalf("put method: %d %s", methodRec.Code, methodRec.Body.String())
	}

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
	return h, stub, api.ID, "dev"
}

func TestParseAuthorizerResponse(t *testing.T) {
	t.Parallel()
	allowed, ctx, err := parseAuthorizerResponse([]byte(`{"isAuthorized":true,"context":{"role":"admin"}}`))
	if err != nil || !allowed || ctx["role"] != "admin" {
		t.Fatalf("allowed=%v ctx=%v err=%v", allowed, ctx, err)
	}
	allowed, _, err = parseAuthorizerResponse([]byte(`{"policyDocument":{"Version":"2012-10-17","Statement":[{"Effect":"Deny","Action":"execute-api:Invoke","Resource":"*"}]}}`))
	if err != nil || allowed {
		t.Fatalf("deny policy: allowed=%v err=%v", allowed, err)
	}
}
