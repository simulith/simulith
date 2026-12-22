package lambda

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/simulith/simulith/runtime/internal/state"
)

type functionVersionItem struct {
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
	State        string            `json:"State"`
	RevisionId   string            `json:"RevisionId"`
	LastModified string            `json:"LastModified"`
	Version      string            `json:"Version"`
	PackageType  string            `json:"PackageType"`
	Environment  *envVarsResponse  `json:"Environment,omitempty"`
}

func toFunctionVersionItem(fn state.LambdaFunction) functionVersionItem {
	item := functionVersionItem{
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
		State:        fn.State,
		RevisionId:   fn.RevisionID,
		LastModified: formatLambdaTimestamp(fn.LastModified),
		Version:      "$LATEST",
		PackageType:  "Zip",
	}
	if len(fn.Environment) > 0 {
		item.Environment = &envVarsResponse{Variables: fn.Environment}
	}
	return item
}

func toPublishedFunctionVersionItem(ver state.LambdaFunctionVersion) functionVersionItem {
	return functionVersionItem{
		FunctionName: ver.FunctionName,
		FunctionArn:  ver.VersionArn,
		Runtime:      ver.Runtime,
		Handler:      ver.Handler,
		Role:         ver.Role,
		Description:  ver.Description,
		CodeSize:     ver.CodeSize,
		CodeSha256:   ver.CodeSha256,
		Timeout:      ver.Timeout,
		MemorySize:   ver.MemorySize,
		State:        "Active",
		LastModified: formatLambdaTimestamp(ver.CreatedAt),
		Version:      strconv.Itoa(ver.Version),
		PackageType:  "Zip",
	}
}

func (h *Handler) listVersionsByFunction(w http.ResponseWriter, r *http.Request, name string) {
	fn, err := h.Store.GetFunction(r.Context(), name)
	if err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			writeError(w, http.StatusNotFound, "ResourceNotFoundException",
				"Function not found: "+h.functionArn(name))
			return
		}
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to load function")
		return
	}

	versions := []functionVersionItem{toFunctionVersionItem(fn)}
	published, err := h.Store.ListFunctionVersions(r.Context(), name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ServiceException", "failed to list function versions")
		return
	}
	for _, ver := range published {
		versions = append(versions, toPublishedFunctionVersionItem(ver))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"Versions": versions,
	})
}
