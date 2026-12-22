package protocol

import "net/http"

// restHandler is implemented by REST-protocol handlers that can self-identify
// their requests (S3, Lambda, …).
type restHandler interface {
	http.Handler
	Handles(*http.Request) bool
}

// RootHandler routes Cognito JWKS, Route 53 REST, Lambda, API Gateway, CloudFront
// (viewer + REST), S3, and AWS JSON/Query requests.
type RootHandler struct {
	Cognito    http.Handler
	CloudFront http.Handler
	Route53    http.Handler
	Schemas    http.Handler
	S3         http.Handler
	Lambda     http.Handler
	APIGateway http.Handler
	AWS        http.Handler
}

// NewRootHandler builds the runtime root HTTP handler.
func NewRootHandler(cognitoHandler, cloudfrontHandler, route53Handler, schemasHandler, s3Handler, lambdaHandler, apigatewayHandler, awsHandler http.Handler) *RootHandler {
	return &RootHandler{
		Cognito:    cognitoHandler,
		CloudFront: cloudfrontHandler,
		Route53:    route53Handler,
		Schemas:    schemasHandler,
		S3:         s3Handler,
		Lambda:     lambdaHandler,
		APIGateway: apigatewayHandler,
		AWS:        awsHandler,
	}
}

// ServeHTTP implements http.Handler.
func (h *RootHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Cognito JWKS before S3 so /{poolId}/.well-known/jwks.json is not treated as an object key.
	// Lambda before S3: paths like /2015-03-31/event-source-mappings match S3 path-style
	// object URLs (bucket "2015-03-31", key "event-source-mappings") if checked first.
	// API Gateway before CloudFront so custom-domain API paths (e.g. /api/* on
	// custom API Gateway domains) win over the static-site viewer on the same host.
	for _, handler := range []http.Handler{h.Cognito, h.Route53, h.Schemas, h.Lambda, h.APIGateway, h.CloudFront, h.S3} {
		if handler == nil {
			continue
		}
		if rh, ok := handler.(restHandler); ok && rh.Handles(r) {
			handler.ServeHTTP(w, r)
			return
		}
	}
	h.AWS.ServeHTTP(w, r)
}
