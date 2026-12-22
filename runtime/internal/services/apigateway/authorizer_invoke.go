package apigateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

type requestAuthorizerEvent struct {
	Type                            string              `json:"type"`
	MethodArn                       string              `json:"methodArn"`
	Resource                        string              `json:"resource"`
	Path                            string              `json:"path"`
	HTTPMethod                      string              `json:"httpMethod"`
	Headers                         map[string]string   `json:"headers"`
	MultiValueHeaders               map[string][]string `json:"multiValueHeaders,omitempty"`
	QueryStringParameters           map[string]string   `json:"queryStringParameters,omitempty"`
	MultiValueQueryStringParameters map[string][]string `json:"multiValueQueryStringParameters,omitempty"`
	PathParameters                  map[string]string   `json:"pathParameters,omitempty"`
	StageVariables                  map[string]string   `json:"stageVariables,omitempty"`
	RequestContext                  map[string]any      `json:"requestContext"`
}

type tokenAuthorizerEvent struct {
	Type               string `json:"type"`
	AuthorizationToken string `json:"authorizationToken"`
	MethodArn          string `json:"methodArn"`
}

type authorizerLambdaResponse struct {
	IsAuthorized    *bool          `json:"isAuthorized"`
	PrincipalID     string         `json:"principalId"`
	PolicyDocument  policyDocument `json:"policyDocument"`
	Context         map[string]any `json:"context"`
}

type policyDocument struct {
	Version   string            `json:"Version"`
	Statement []policyStatement `json:"Statement"`
}

type policyStatement struct {
	Action   string `json:"Action"`
	Effect   string `json:"Effect"`
	Resource string `json:"Resource"`
}

func (h *Handler) authorizeRequest(
	ctx context.Context,
	r *http.Request,
	info invokePathInfo,
	res state.APIGatewayResource,
	method state.APIGatewayMethod,
	pathParams map[string]string,
	body []byte,
) (map[string]any, bool, error) {
	authType := strings.ToUpper(strings.TrimSpace(method.AuthorizationType))
	if authType != "CUSTOM" {
		return nil, true, nil
	}
	if strings.TrimSpace(method.AuthorizerID) == "" {
		return nil, false, nil
	}

	authorizer, err := h.Store.GetAuthorizer(ctx, info.restAPIID, method.AuthorizerID)
	if err != nil {
		if errors.Is(err, state.ErrAuthorizerNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}

	fnName, err := functionNameFromIntegrationURI(authorizer.AuthorizerURI)
	if err != nil {
		return nil, false, fmt.Errorf("invalid authorizer uri: %w", err)
	}

	methodArn := fmt.Sprintf(
		"arn:aws:execute-api:%s:000000000000:%s/%s/%s/%s",
		h.Region, info.restAPIID, info.stageName, method.HTTPMethod, strings.TrimPrefix(res.Path, "/"),
	)

	var eventJSON []byte
	switch strings.ToUpper(authorizer.Type) {
	case "TOKEN":
		token := extractIdentityValue(r, authorizer.IdentitySource)
		event := tokenAuthorizerEvent{
			Type:               "TOKEN",
			AuthorizationToken: token,
			MethodArn:          methodArn,
		}
		eventJSON, err = json.Marshal(event)
	default:
		event := buildRequestAuthorizerEvent(r, res.Path, info, method, pathParams, body, methodArn)
		eventJSON, err = json.Marshal(event)
	}
	if err != nil {
		return nil, false, err
	}

	payload, fnErr, err := h.Lambda.InvokeSync(ctx, fnName, eventJSON)
	if err != nil {
		return nil, false, err
	}
	if fnErr != "" {
		return nil, false, nil
	}

	allowed, authCtx, err := parseAuthorizerResponse(payload)
	if err != nil {
		return nil, false, err
	}
	return authCtx, allowed, nil
}

func buildRequestAuthorizerEvent(
	r *http.Request,
	resourcePath string,
	info invokePathInfo,
	method state.APIGatewayMethod,
	pathParams map[string]string,
	body []byte,
	methodArn string,
) requestAuthorizerEvent {
	headers := requestHeadersMap(r)
	multiHeaders := map[string][]string{}
	for k, vals := range r.Header {
		multiHeaders[strings.ToLower(k)] = append([]string(nil), vals...)
	}
	query := map[string]string{}
	multiQuery := map[string][]string{}
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			query[k] = vals[0]
		}
		multiQuery[k] = append([]string(nil), vals...)
	}
	event := requestAuthorizerEvent{
		Type:                            "REQUEST",
		MethodArn:                       methodArn,
		Resource:                        resourcePath,
		Path:                            info.requestPath,
		HTTPMethod:                      method.HTTPMethod,
		Headers:                         headers,
		MultiValueHeaders:               multiHeaders,
		QueryStringParameters:           query,
		MultiValueQueryStringParameters: multiQuery,
		PathParameters:                  pathParams,
		StageVariables:                  map[string]string{},
		RequestContext: map[string]any{
			"accountId":  "000000000000",
			"apiId":      info.restAPIID,
			"stage":      info.stageName,
			"httpMethod": method.HTTPMethod,
			"path":       info.requestPath,
		},
	}
	_ = body
	return event
}

func extractIdentityValue(r *http.Request, identitySource string) string {
	identitySource = strings.TrimSpace(identitySource)
	if identitySource == "" {
		return r.Header.Get("Authorization")
	}
	const prefix = "method.request.header."
	if strings.HasPrefix(identitySource, prefix) {
		headerName := strings.TrimPrefix(identitySource, prefix)
		return r.Header.Get(headerName)
	}
	return r.Header.Get("Authorization")
}

func parseAuthorizerResponse(payload []byte) (allowed bool, authCtx map[string]any, err error) {
	var resp authorizerLambdaResponse
	if err := json.Unmarshal(payload, &resp); err != nil {
		return false, nil, err
	}
	if resp.IsAuthorized != nil {
		if *resp.IsAuthorized {
			return true, resp.Context, nil
		}
		return false, nil, nil
	}
	for _, stmt := range resp.PolicyDocument.Statement {
		if strings.EqualFold(stmt.Effect, "Allow") {
			return true, resp.Context, nil
		}
		if strings.EqualFold(stmt.Effect, "Deny") {
			return false, nil, nil
		}
	}
	if resp.PrincipalID != "" {
		return true, resp.Context, nil
	}
	return false, nil, nil
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
}
