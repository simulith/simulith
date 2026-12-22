package apigateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type proxyIntegrationEvent struct {
	Resource                        string            `json:"resource"`
	Path                            string            `json:"path"`
	HTTPMethod                      string            `json:"httpMethod"`
	Headers                         map[string]string `json:"headers"`
	QueryStringParameters           map[string]string `json:"queryStringParameters,omitempty"`
	PathParameters                  map[string]string `json:"pathParameters,omitempty"`
	Body                            string            `json:"body,omitempty"`
	IsBase64Encoded                 bool              `json:"isBase64Encoded"`
	RequestContext                  map[string]any    `json:"requestContext"`
	MultiValueHeaders               map[string][]string `json:"multiValueHeaders,omitempty"`
	MultiValueQueryStringParameters map[string][]string `json:"multiValueQueryStringParameters,omitempty"`
}

type proxyIntegrationResponse struct {
	StatusCode      int               `json:"statusCode"`
	Headers         map[string]string `json:"headers,omitempty"`
	Body            string            `json:"body,omitempty"`
	IsBase64Encoded bool              `json:"isBase64Encoded,omitempty"`
}

func (h *Handler) invokeUserRequest(w http.ResponseWriter, r *http.Request, info invokePathInfo) {
	if h.Lambda == nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "lambda invoke not configured")
		return
	}
	if _, err := h.Store.GetRestAPI(r.Context(), info.restAPIID); err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			http.NotFound(w, r)
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	if _, err := h.Store.GetStage(r.Context(), info.restAPIID, info.stageName); err != nil {
		if errors.Is(err, state.ErrStageNotFound) {
			http.NotFound(w, r)
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}

	resources, err := h.Store.ListResources(r.Context(), info.restAPIID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	res, pathParams, ok := matchResource(resources, info.requestPath)
	if !ok {
		http.NotFound(w, r)
		return
	}

	httpMethod := strings.ToUpper(r.Method)
	method, err := h.resolveMethod(r.Context(), info.restAPIID, res.ID, httpMethod)
	if err != nil {
		if errors.Is(err, state.ErrMethodNotFound) {
			http.NotFound(w, r)
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "unable to read request body")
		return
	}

	authCtx, allowed, err := h.authorizeRequest(r.Context(), r, info, res, method, pathParams, bodyBytes)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusBadGateway, "BadGateway", "authorizer lambda function not found")
			return
		}
		writeError(w, http.StatusBadGateway, "BadGateway", "authorizer invoke failed")
		return
	}
	if !allowed {
		writeUnauthorized(w)
		return
	}

	integration, err := h.Store.GetIntegration(r.Context(), info.restAPIID, res.ID, method.HTTPMethod)
	if err != nil {
		if errors.Is(err, state.ErrIntegrationNotFound) {
			http.NotFound(w, r)
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	if integration.Type != "AWS_PROXY" {
		writeError(w, http.StatusBadGateway, "BadGateway", "unsupported integration type")
		return
	}

	fnName, err := functionNameFromIntegrationURI(integration.URI)
	if err != nil {
		writeError(w, http.StatusBadGateway, "BadGateway", "invalid lambda integration uri")
		return
	}

	event := buildProxyEvent(r, res.Path, info.requestPath, httpMethod, pathParams, bodyBytes)
	if authCtx != nil {
		if event.RequestContext == nil {
			event.RequestContext = map[string]any{}
		}
		event.RequestContext["authorizer"] = authCtx
	}
	eventJSON, err := json.Marshal(event)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}

	payload, fnErr, err := h.Lambda.InvokeSync(r.Context(), fnName, eventJSON)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusBadGateway, "BadGateway", "lambda function not found")
			return
		}
		writeError(w, http.StatusBadGateway, "BadGateway", "lambda invoke failed")
		return
	}
	if fnErr != "" {
		writeError(w, http.StatusBadGateway, "BadGateway", "lambda function error")
		return
	}

	writeProxyResponse(w, payload)
}

func (h *Handler) resolveMethod(ctx context.Context, restAPIID, resourceID, httpMethod string) (state.APIGatewayMethod, error) {
	method, err := h.Store.GetMethod(ctx, restAPIID, resourceID, httpMethod)
	if err == nil {
		return method, nil
	}
	if !errors.Is(err, state.ErrMethodNotFound) {
		return state.APIGatewayMethod{}, err
	}
	return h.Store.GetMethod(ctx, restAPIID, resourceID, "ANY")
}

func matchResource(resources []state.APIGatewayResource, requestPath string) (state.APIGatewayResource, map[string]string, bool) {
	if requestPath == "" {
		requestPath = "/"
	}
	var best state.APIGatewayResource
	var bestParams map[string]string
	found := false
	bestScore := -1

	for _, res := range resources {
		params, exact, ok := matchResourcePath(res.Path, requestPath)
		if !ok {
			continue
		}
		score := pathMatchScore(res.Path, exact)
		if score > bestScore {
			bestScore = score
			best = res
			bestParams = params
			found = true
		}
	}
	return best, bestParams, found
}

func pathMatchScore(template string, exact bool) int {
	if exact {
		return 100000 + len(template)
	}
	if strings.Contains(template, "{proxy+}") {
		return len(strings.TrimSuffix(template, "{proxy+}"))
	}
	literals := 0
	for _, seg := range splitPathSegments(template) {
		if !isPathParamSegment(seg) || seg == "{proxy+}" {
			continue
		}
		literals += len(seg)
	}
	return 10000 + literals*100 + len(template)
}

func splitPathSegments(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func isPathParamSegment(segment string) bool {
	return strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}")
}

func matchResourcePath(template, requestPath string) (map[string]string, bool, bool) {
	if template == requestPath {
		return nil, true, true
	}
	if strings.Contains(template, "{proxy+}") {
		prefix := strings.TrimSuffix(template, "{proxy+}")
		if prefix == "/" {
			if requestPath == "/" {
				return nil, false, false
			}
			proxy := strings.TrimPrefix(requestPath, "/")
			if proxy == "" {
				return nil, false, false
			}
			return map[string]string{"proxy": proxy}, false, true
		}
		if strings.HasPrefix(requestPath, prefix) {
			proxy := strings.TrimPrefix(requestPath, prefix)
			if proxy == "" {
				return nil, false, false
			}
			return map[string]string{"proxy": strings.TrimPrefix(proxy, "/")}, false, true
		}
	}

	tmplSegs := splitPathSegments(template)
	reqSegs := splitPathSegments(requestPath)
	if len(tmplSegs) != len(reqSegs) {
		return nil, false, false
	}

	params := map[string]string{}
	for i, tmplSeg := range tmplSegs {
		reqSeg := reqSegs[i]
		if isPathParamSegment(tmplSeg) {
			if tmplSeg == "{proxy+}" || reqSeg == "" {
				return nil, false, false
			}
			params[tmplSeg[1:len(tmplSeg)-1]] = reqSeg
			continue
		}
		if tmplSeg != reqSeg {
			return nil, false, false
		}
	}
	return params, false, true
}

func functionNameFromIntegrationURI(uri string) (string, error) {
	const marker = ":function:"
	idx := strings.LastIndex(uri, marker)
	if idx < 0 {
		return "", fmt.Errorf("missing function arn")
	}
	name := uri[idx+len(marker):]
	if j := strings.Index(name, "/"); j >= 0 {
		name = name[:j]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("empty function name")
	}
	return name, nil
}

// requestHeadersMap builds the Lambda proxy integration headers map with
// lowercase keys, matching AWS API Gateway behavior.
func requestHeadersMap(r *http.Request) map[string]string {
	headers := map[string]string{}
	for k, vals := range r.Header {
		if len(vals) > 0 {
			headers[strings.ToLower(k)] = vals[0]
		}
	}
	return headers
}

func buildProxyEvent(r *http.Request, resourcePath, path, httpMethod string, pathParams map[string]string, body []byte) proxyIntegrationEvent {
	headers := requestHeadersMap(r)
	query := map[string]string{}
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			query[k] = vals[0]
		}
	}
	event := proxyIntegrationEvent{
		Resource:              resourcePath,
		Path:                  path,
		HTTPMethod:            httpMethod,
		Headers:               headers,
		QueryStringParameters: query,
		PathParameters:        pathParams,
		IsBase64Encoded:       false,
		RequestContext: map[string]any{
			"httpMethod": httpMethod,
			"path":       path,
		},
	}
	if len(body) > 0 {
		event.Body = string(body)
	}
	return event
}

func writeProxyResponse(w http.ResponseWriter, payload []byte) {
	var resp proxyIntegrationResponse
	if err := json.Unmarshal(payload, &resp); err != nil || resp.StatusCode == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
		return
	}
	for k, v := range resp.Headers {
		w.Header().Set(k, v)
	}
	body := []byte(resp.Body)
	if resp.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(resp.Body)
		if err != nil {
			writeError(w, http.StatusBadGateway, "BadGateway", "invalid base64 lambda response body")
			return
		}
		body = decoded
	}
	if w.Header().Get("Content-Type") == "" && len(body) > 0 {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(resp.StatusCode)
	if len(body) > 0 {
		_, _ = w.Write(body)
	}
}
