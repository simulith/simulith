package lambda

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

// createFunctionRequest mirrors the subset of the AWS CreateFunction request body.
type createFunctionRequest struct {
	FunctionName string `json:"FunctionName"`
	Runtime      string `json:"Runtime"`
	Handler      string `json:"Handler"`
	Role         string `json:"Role"`
	Description  string `json:"Description"`
	Timeout      int    `json:"Timeout"`
	MemorySize   int    `json:"MemorySize"`
	Code         struct {
		ZipFile string `json:"ZipFile"` // base64-encoded zip
	} `json:"Code"`
	Environment struct {
		Variables map[string]string `json:"Variables"`
	} `json:"Environment"`
	Layers    []string           `json:"Layers"`
	VpcConfig *vpcConfigRequest  `json:"VpcConfig"`
}

type layerRefResponse struct {
	Arn string `json:"Arn"`
}

// functionConfiguration is the AWS FunctionConfiguration shape returned by CRUD operations.
type functionConfiguration struct {
	FunctionName string            `json:"FunctionName"`
	FunctionArn  string            `json:"FunctionArn"`
	Runtime      string            `json:"Runtime"`
	Handler      string            `json:"Handler"`
	Role         string            `json:"Role"`
	Description  string            `json:"Description"`
	CodeSize     int64             `json:"CodeSize"`
	CodeSha256   string            `json:"CodeSha256"`
	Timeout      int               `json:"Timeout"`
	MemorySize   int               `json:"MemorySize"`
	State             string            `json:"State"`
	LastUpdateStatus  string            `json:"LastUpdateStatus"`
	PackageType       string            `json:"PackageType"`
	RevisionId        string            `json:"RevisionId"`
	LastModified string            `json:"LastModified"`
	Environment  *envVarsResponse     `json:"Environment,omitempty"`
	Layers       []layerRefResponse   `json:"Layers,omitempty"`
	VpcConfig    *vpcConfigResponse   `json:"VpcConfig,omitempty"`
}

type envVarsResponse struct {
	Variables map[string]string `json:"Variables"`
}

func (h *Handler) functionArn(name string) string {
	return fmt.Sprintf("arn:aws:lambda:%s:%s:function:%s", h.Region, h.AccountID, parseFunctionName(name))
}

// parseFunctionName accepts a Lambda function name or full/partial ARN and returns the bare name.
func parseFunctionName(nameOrArn string) string {
	const marker = ":function:"
	if i := strings.Index(nameOrArn, marker); i >= 0 {
		rest := nameOrArn[i+len(marker):]
		if j := strings.Index(rest, ":"); j >= 0 {
			return rest[:j]
		}
		return rest
	}
	return nameOrArn
}

func newRevisionID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func formatLambdaTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z0700")
}

func toFunctionConfiguration(fn state.LambdaFunction) functionConfiguration {
	cfg := functionConfiguration{
		FunctionName: fn.FunctionName,
		FunctionArn:  fn.FunctionArn,
		Runtime:      fn.Runtime,
		Handler:      fn.Handler,
		Role:         fn.Role,
		Description:  fn.Description,
		CodeSize:     fn.CodeSize,
		CodeSha256:   fn.CodeSha256,
		Timeout:      fn.Timeout,
		MemorySize:   fn.MemorySize,
		State:            fn.State,
		LastUpdateStatus: "Successful",
		PackageType:      "Zip",
		RevisionId:       fn.RevisionID,
		LastModified: formatLambdaTimestamp(fn.LastModified),
	}
	if len(fn.Environment) > 0 {
		cfg.Environment = &envVarsResponse{Variables: fn.Environment}
	}
	if len(fn.Layers) > 0 {
		cfg.Layers = make([]layerRefResponse, 0, len(fn.Layers))
		for _, arn := range fn.Layers {
			cfg.Layers = append(cfg.Layers, layerRefResponse{Arn: arn})
		}
	}
	if vpc := toVpcConfigResponse(fn.VpcConfig); vpc != nil {
		cfg.VpcConfig = vpc
	}
	return cfg
}

func (h *Handler) createFunction(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "failed to read request body")
		return
	}

	var req createFunctionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "invalid JSON: "+err.Error())
		return
	}

	if req.FunctionName == "" {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "FunctionName is required")
		return
	}
	if req.Code.ZipFile == "" {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Code.ZipFile is required")
		return
	}
	if err := h.resolveLayerArns(r.Context(), req.Layers); err != nil {
		var paramErr *invalidParamError
		if errors.As(err, &paramErr) {
			writeError(w, http.StatusBadRequest, "InvalidParameterValueException", paramErr.Error())
			return
		}
		h.Logger.Error("lambda createFunction: layer validation", "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to validate layers")
		return
	}

	zipBytes, err := decodeZipFile(req.Code.ZipFile)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidParameterValueException", "Code.ZipFile must be valid base64")
		return
	}

	// Reject duplicates before touching the filesystem
	if _, err := h.Store.GetFunction(r.Context(), req.FunctionName); err == nil {
		writeError(w, http.StatusConflict, "ResourceConflictException",
			fmt.Sprintf("Function already exist: %s", h.functionArn(req.FunctionName)))
		return
	} else if !errors.Is(err, state.ErrFunctionNotFound) {
		h.Logger.Error("lambda createFunction: existence check failed", "name", req.FunctionName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to check function existence")
		return
	}

	// Apply defaults
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = 3
	}
	memorySize := req.MemorySize
	if memorySize <= 0 {
		memorySize = 128
	}

	// Compute code hash
	sum := sha256.Sum256(zipBytes)
	codeSha256 := base64.StdEncoding.EncodeToString(sum[:])

	// Persist zip to disk
	zipDir := filepath.Join(h.Store.LambdaDataDir(), req.FunctionName)
	if err := os.MkdirAll(zipDir, 0o755); err != nil {
		h.Logger.Error("lambda createFunction: mkdir failed", "name", req.FunctionName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to create function directory")
		return
	}
	zipPath := filepath.Join(zipDir, "code.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		h.Logger.Error("lambda createFunction: write zip failed", "name", req.FunctionName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to store function code")
		return
	}

	fn := state.LambdaFunction{
		FunctionName: req.FunctionName,
		FunctionArn:  h.functionArn(req.FunctionName),
		Runtime:      req.Runtime,
		Handler:      req.Handler,
		Role:         req.Role,
		Description:  req.Description,
		CodeSize:     int64(len(zipBytes)),
		CodeSha256:   codeSha256,
		Timeout:      timeout,
		MemorySize:   memorySize,
		Environment:  req.Environment.Variables,
		Layers:       append([]string(nil), req.Layers...),
		VpcConfig:    cloneVpcConfig(vpcConfigFromRequest(req.VpcConfig)),
		State:        "Active",
		RevisionID:   newRevisionID(),
		LastModified: time.Now().UTC(),
	}

	if err := h.Store.CreateFunction(r.Context(), fn); err != nil {
		if errors.Is(err, state.ErrFunctionExists) {
			writeError(w, http.StatusConflict, "ResourceConflictException",
				fmt.Sprintf("Function already exist: %s", h.functionArn(req.FunctionName)))
			return
		}
		h.Logger.Error("lambda createFunction: store failed", "name", req.FunctionName, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to persist function metadata")
		return
	}

	writeJSON(w, http.StatusCreated, toFunctionConfiguration(fn))
}

func (h *Handler) listFunctions(w http.ResponseWriter, r *http.Request) {
	fns, err := h.Store.ListFunctions(r.Context())
	if err != nil {
		h.Logger.Error("lambda listFunctions: store failed", "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to list functions")
		return
	}

	cfgs := make([]functionConfiguration, 0, len(fns))
	for _, fn := range fns {
		cfgs = append(cfgs, toFunctionConfiguration(fn))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"Functions": cfgs,
	})
}

func (h *Handler) getFunction(w http.ResponseWriter, r *http.Request, name string) {
	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda getFunction: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get function")
		return
	}

	port := h.Port
	if port == "" {
		port = "4566"
	}
	codeLocation := fmt.Sprintf("http://localhost:%s/2015-03-31/functions/%s/code", port, name)

	writeJSON(w, http.StatusOK, map[string]any{
		"Configuration": toFunctionConfiguration(fn),
		"Code": map[string]string{
			"Location": codeLocation,
		},
	})
}

func (h *Handler) getFunctionConfiguration(w http.ResponseWriter, r *http.Request, name string) {
	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda getFunctionConfiguration: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to get function configuration")
		return
	}

	writeJSON(w, http.StatusOK, toFunctionConfiguration(fn))
}

func (h *Handler) deleteFunction(w http.ResponseWriter, r *http.Request, name string) {
	if err := h.Store.DeleteFunction(r.Context(), name); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				fmt.Sprintf("Function not found: %s", h.functionArn(name)))
			return
		}
		h.Logger.Error("lambda deleteFunction: store failed", "name", name, "error", err)
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to delete function")
		return
	}

	_ = h.Store.DeleteEventSourceMappingsForFunction(r.Context(), name)
	_ = h.Store.DeleteFunctionURL(r.Context(), name)

	// Remove zip from disk; missing directory is not an error
	zipDir := filepath.Join(h.Store.LambdaDataDir(), name)
	if err := os.RemoveAll(zipDir); err != nil && !os.IsNotExist(err) {
		h.Logger.Error("lambda deleteFunction: remove zip failed", "name", name, "error", err)
	}

	w.WriteHeader(http.StatusNoContent)
}
