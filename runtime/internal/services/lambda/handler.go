package lambda

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/state"
)

// DynamoDBStreamsSource lists stream metadata and records for the ESM poller.
type DynamoDBStreamsSource interface {
	GetDynamoDBStream(ctx context.Context, streamArn string) (state.StoredDynamoDBStream, error)
	ListDynamoDBStreamRecords(ctx context.Context, streamArn, afterSequence string, limit int) ([]state.StoredDynamoDBStreamRecord, error)
}

// Handler serves Lambda REST API requests on the runtime HTTP port.
type Handler struct {
	Store       state.LambdaStore
	Logs        state.CloudWatchLogsStore // optional; SQLite composite store
	SQS         state.SQSStore
	DynamoDB    DynamoDBStreamsSource
	Region      string
	AccountID   string
	Host        string
	Port        string
	SigV4       *sigv4.Verifier
	Logger      *slog.Logger
	Executor    CommandRunner
	endpointURL string
}

// NewHandler builds a Lambda REST handler.
func NewHandler(logger *slog.Logger, auth config.Auth, store state.LambdaStore, host, port string) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	region := auth.Region
	if region == "" {
		region = defaultRegion
	}
	sigv4Cfg := sigv4.Config{
		ValidateSignatures: auth.ValidateSignatures,
		AccessKeyID:        auth.AccessKeyID,
		SecretAccessKey:    auth.SecretAccessKey,
		Region:             region,
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "4566"
	}
	return &Handler{
		Store:       store,
		Logs:        cloudWatchLogsFromStore(store),
		Region:      region,
		AccountID:   defaultAccountID,
		Host:        host,
		Port:        port,
		endpointURL: lambdaEndpointURL(host, port),
		SigV4:       sigv4.NewVerifier(sigv4Cfg),
		Logger:      logger,
	}
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if name := functionURLPathName(r); name != "" {
		if h.serveFunctionURLPath(w, r, name) {
			return
		}
	}
	if h.serveLayerPath(w, r) {
		return
	}

	if err := h.SigV4.Verify(r, nil, serviceName); err != nil {
		writeError(w, http.StatusForbidden, "AccessDeniedException", err.Error())
		return
	}

	switch {
	case r.Method == http.MethodPost && isFunctionsCollectionPath(r):
		h.createFunction(w, r)

	case r.Method == http.MethodGet && isFunctionsCollectionPath(r):
		h.listFunctions(w, r)

	case r.Method == http.MethodPost && isInvokePath(r) != "":
		h.invokeFunction(w, r, isInvokePath(r))

	case r.Method == http.MethodPut && isUpdateCodePath(r) != "":
		h.updateFunctionCode(w, r, isUpdateCodePath(r))

	case r.Method == http.MethodPut && isUpdateConfigurationPath(r) != "":
		h.updateFunctionConfiguration(w, r, isUpdateConfigurationPath(r))

	case r.Method == http.MethodPost && isESMCollectionPath(r):
		h.createEventSourceMapping(w, r)

	case r.Method == http.MethodGet && isESMCollectionPath(r):
		h.listEventSourceMappings(w, r)

	case r.Method == http.MethodGet && isESMItemPath(r) != "":
		h.getEventSourceMapping(w, r, isESMItemPath(r))

	case r.Method == http.MethodPost && isAddPolicyPath(r) != "":
		h.addPermission(w, r, isAddPolicyPath(r))

	case r.Method == http.MethodPost && isPermissionCollectionPath(r) != "":
		h.addPermission(w, r, isPermissionCollectionPath(r))

	case r.Method == http.MethodDelete:
		if name, statementID, ok := isRemovePolicyPath(r); ok {
			h.removePermission(w, r, name, statementID)
			return
		}
		if name, statementID, ok := isPermissionItemPath(r); ok {
			h.removePermission(w, r, name, statementID)
			return
		}
		if isESMItemPath(r) != "" {
			h.deleteEventSourceMapping(w, r, isESMItemPath(r))
			return
		}
		if isFunctionItemPath(r) != "" {
			h.deleteFunction(w, r, isFunctionItemPath(r))
			return
		}

	case r.Method == http.MethodGet && isCodeSigningConfigPath(r) != "":
		h.getFunctionCodeSigningConfig(w, r, isCodeSigningConfigPath(r))

	case r.Method == http.MethodGet && isFunctionPolicyPath(r) != "":
		h.getFunctionPolicy(w, r, isFunctionPolicyPath(r))

	case r.Method == http.MethodGet && isFunctionConfigurationPath(r) != "":
		h.getFunctionConfiguration(w, r, isFunctionConfigurationPath(r))

	case r.Method == http.MethodGet && isListVersionsPath(r) != "":
		h.listVersionsByFunction(w, r, isListVersionsPath(r))

	case r.Method == http.MethodGet && isFunctionItemPath(r) != "":
		h.getFunction(w, r, isFunctionItemPath(r))

	default:
		writeError(w, http.StatusNotImplemented, "NotImplemented", "Lambda operation not implemented")
	}
}

// writeJSON writes a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes a Lambda-style JSON error response.
func writeError(w http.ResponseWriter, status int, errType, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"__type":  errType,
		"Message": message,
	})
}
