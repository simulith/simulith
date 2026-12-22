package cognito

import (
	"net/http"
	"strings"
	"sync"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultAccountID = "000000000000"
	serviceNS        = "com.amazonaws.cognito-idp"
)

// Handler serves Cognito IDP JSON 1.1 operations and JWKS GETs.
type Handler struct {
	Store        state.CognitoStore
	Region       string
	AccountID    string
	Lambda       LambdaInvoker
	authSessions *sync.Map
	pendingCodes *sync.Map // signup / password-reset codes (local dev)
	outbox       outboxWriter // optional SES outbox (SQLite store)
}

// NewHandler builds a Cognito handler.
func NewHandler(store state.CognitoStore, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, Region: region, AccountID: accountID, outbox: outboxFromStore(store)}
}

// Handles reports whether r is a Cognito JWKS GET.
func (h *Handler) Handles(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	return strings.HasSuffix(path, "/.well-known/jwks.json")
}

// ServeHTTP serves JWKS for GET /{userPoolId}/.well-known/jwks.json.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.Handles(r) {
		http.NotFound(w, r)
		return
	}
	h.serveJWKS(w, r)
}
