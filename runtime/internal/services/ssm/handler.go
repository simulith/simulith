package ssm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Handler serves SSM Parameter Store operations over AWS JSON 1.0 / 1.1.
type Handler struct {
	Store     state.SSMStore
	EC2       EC2SessionNodes
	Region    string
	AccountID string

	mu          sync.Mutex
	sessions    map[string]*sessionRecord
	dataBridges map[string]*dataChannelBridge
}

// NewHandler builds an SSM handler. ec2 may be nil to disable Session Manager bridge APIs.
func NewHandler(store state.SSMStore, ec2 EC2SessionNodes, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, EC2: ec2, Region: region, AccountID: accountID}
}

// ServeOperation handles a supported SSM operation. Returns true if the operation was handled.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "PutParameter":
		h.putParameter(w, op, body)
		return true
	case "GetParameter":
		h.getParameter(w, op, body)
		return true
	case "DeleteParameter":
		h.deleteParameter(w, op, body)
		return true
	case "DeleteParameters":
		h.deleteParameters(w, op, body)
		return true
	case "GetParameters":
		h.getParameters(w, op, body)
		return true
	case "GetParametersByPath":
		h.getParametersByPath(w, op, body)
		return true
	case "DescribeParameters":
		h.describeParameters(w, op, body)
		return true
	case "AddTagsToResource":
		h.addTagsToResource(w, op, body)
		return true
	case "RemoveTagsFromResource":
		h.removeTagsFromResource(w, op, body)
		return true
	case "ListTagsForResource":
		h.listTagsForResource(w, op, body)
		return true
	case "DescribeInstanceInformation":
		h.describeInstanceInformation(w, op, body)
		return true
	case "GetConnectionStatus":
		h.getConnectionStatus(w, op, body)
		return true
	case "StartSession":
		h.startSession(w, op, body)
		return true
	case "TerminateSession":
		h.terminateSession(w, op, body)
		return true
	case "DescribeSessions":
		h.describeSessions(w, op, body)
		return true
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
		return true
	}
}

type putParameterRequest struct {
	Name      string   `json:"Name"`
	Value     string   `json:"Value"`
	Type      string   `json:"Type"`
	Overwrite *bool    `json:"Overwrite"`
	DataType  string   `json:"DataType"`
	KeyId     string   `json:"KeyId"`
	Tier      string   `json:"Tier"`
	Policies  string   `json:"Policies"`
	Tags      []APITag `json:"Tags"`
}

type getParameterRequest struct {
	Name             string `json:"Name"`
	WithDecryption   *bool  `json:"WithDecryption"`
}

type deleteParameterRequest struct {
	Name string `json:"Name"`
}

type deleteParametersRequest struct {
	Names []string `json:"Names"`
}

type getParametersRequest struct {
	Names          []string `json:"Names"`
	WithDecryption *bool    `json:"WithDecryption"`
}

type getParametersByPathRequest struct {
	Path             string `json:"Path"`
	Recursive          *bool  `json:"Recursive"`
	MaxResults         *int   `json:"MaxResults"`
	NextToken          string `json:"NextToken"`
	WithDecryption     *bool  `json:"WithDecryption"`
}

func (h *Handler) putParameter(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req putParameterRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if err := ValidateParameterName(req.Name); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if strings.TrimSpace(req.Value) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Value is required"))
		return
	}

	overwrite := false
	if req.Overwrite != nil {
		overwrite = *req.Overwrite
	}

	ctx := context.Background()
	existing, err := h.Store.GetParameter(ctx, req.Name)
	if err != nil && !errors.Is(err, state.ErrParameterNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter"))
		return
	}

	if existing != nil && !overwrite {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ParameterAlreadyExists",
			"The parameter already exists. To overwrite this value, set the overwrite option in the request to true.",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	typ := strings.TrimSpace(req.Type)
	if existing != nil {
		if typ == "" {
			typ = existing.Type
		}
	} else if typ == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Type is required when creating a parameter"))
		return
	}
	if err := ValidateParameterType(typ); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	if err := ValidatePutParameterPolicies(req.Policies); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tier, err := ResolvePutParameterTier(req.Tier, existing)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if tier == paramTierStandard {
		if err := ValidateStandardValueSize(req.Value); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
	} else if tier == "Advanced" {
		if err := ValidateAdvancedValueSize(req.Value); err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
	}

	tagsJSON, err := TagsJSONFromAPI(req.Tags)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid Tags"))
		return
	}
	if len(req.Tags) > 0 {
		if existing != nil {
			tagsJSON, err = mergeTagsIntoJSON(existing.TagsJSON, req.Tags)
		}
	} else if existing != nil {
		tagsJSON = existing.TagsJSON
	}
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid Tags"))
		return
	}

	stored := state.StoredParameter{
		Name:     req.Name,
		Type:     typ,
		Value:    req.Value,
		DataType: strings.TrimSpace(req.DataType),
		Tier:     tier,
		TagsJSON: tagsJSON,
	}
	if typ == paramTypeSecureString {
		stored.Value = EncryptSecureString(req.Value)
	}
	if err := h.Store.PutParameter(ctx, stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store parameter"))
		return
	}

	updated, err := h.Store.GetParameter(ctx, req.Name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter after put"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Version": int64(updated.Version),
		"Tier":    ParameterTier(updated),
	})
}

func (h *Handler) getParameter(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getParameterRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if err := ValidateParameterName(req.Name); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	p, err := h.Store.GetParameter(context.Background(), req.Name)
	if err != nil {
		if errors.Is(err, state.ErrParameterNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ParameterNotFound",
				"The parameter could not be found. Verify the name and try again.",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter"))
		return
	}

	withDecryption := false
	if req.WithDecryption != nil {
		withDecryption = *req.WithDecryption
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Parameter": StoredParameterToAPI(p, h.Region, h.AccountID, withDecryption),
	})
}

func (h *Handler) deleteParameter(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteParameterRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if err := ValidateParameterName(req.Name); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	deleted, err := h.Store.DeleteParameter(context.Background(), req.Name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete parameter"))
		return
	}
	if !deleted {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ParameterNotFound",
			"The parameter could not be found. Verify the name and try again.",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) deleteParameters(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteParametersRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if len(req.Names) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Names is required"))
		return
	}
	if len(req.Names) > maxDeleteParametersNames {
		writeServiceError(w, op.Protocol, awserrors.Validation(fmt.Sprintf("Names must contain at most %d items", maxDeleteParametersNames)))
		return
	}

	ctx := context.Background()
	var deleted, invalid []string

	for _, raw := range req.Names {
		name := strings.TrimSpace(raw)
		if err := ValidateParameterName(name); err != nil {
			invalid = append(invalid, name)
			continue
		}
		ok, err := h.Store.DeleteParameter(ctx, name)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete parameter"))
			return
		}
		if !ok {
			invalid = append(invalid, name)
			continue
		}
		deleted = append(deleted, name)
	}

	sort.Strings(deleted)
	sort.Strings(invalid)

	writeJSON(w, op.Protocol, map[string]any{
		"DeletedParameters": deleted,
		"InvalidParameters": invalid,
	})
}

func (h *Handler) getParameters(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getParametersRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if len(req.Names) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Names is required"))
		return
	}
	if len(req.Names) > maxGetParametersNames {
		writeServiceError(w, op.Protocol, awserrors.Validation(fmt.Sprintf("Names must contain at most %d items", maxGetParametersNames)))
		return
	}

	withDecryption := false
	if req.WithDecryption != nil {
		withDecryption = *req.WithDecryption
	}

	ctx := context.Background()
	var parameters []APIParameter
	var invalid []string

	for _, raw := range req.Names {
		name := strings.TrimSpace(raw)
		if err := ValidateParameterName(name); err != nil {
			invalid = append(invalid, name)
			continue
		}
		p, err := h.Store.GetParameter(ctx, name)
		if err != nil {
			if errors.Is(err, state.ErrParameterNotFound) {
				invalid = append(invalid, name)
				continue
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter"))
			return
		}
		parameters = append(parameters, StoredParameterToAPI(p, h.Region, h.AccountID, withDecryption))
	}

	sort.Slice(parameters, func(i, j int) bool {
		return parameters[i].Name < parameters[j].Name
	})
	sort.Strings(invalid)

	out := map[string]any{"Parameters": parameters}
	if len(invalid) > 0 {
		out["InvalidParameters"] = invalid
	} else {
		out["InvalidParameters"] = []string{}
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) getParametersByPath(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getParametersByPathRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}

	pathPrefix, err := NormalizePath(req.Path)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	recursive := false
	if req.Recursive != nil {
		recursive = *req.Recursive
	}

	offset, err := ParsePathPageToken(req.NextToken)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"InvalidNextToken",
			"The token is not valid.",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	maxResults := defaultPathPageSize
	if req.MaxResults != nil {
		maxResults = ClampPathMaxResults(*req.MaxResults)
	}

	withDecryption := false
	if req.WithDecryption != nil {
		withDecryption = *req.WithDecryption
	}

	ctx := context.Background()
	allNames, err := h.Store.ListParameterNames(ctx)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list parameters"))
		return
	}

	matched := FilterNamesByPath(allNames, pathPrefix, recursive)
	pageNames, nextToken := PaginateNames(matched, offset, maxResults)

	parameters := make([]APIParameter, 0, len(pageNames))
	for _, name := range pageNames {
		p, err := h.Store.GetParameter(ctx, name)
		if err != nil {
			if errors.Is(err, state.ErrParameterNotFound) {
				continue
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter"))
			return
		}
		parameters = append(parameters, StoredParameterToAPI(p, h.Region, h.AccountID, withDecryption))
	}

	out := map[string]any{"Parameters": parameters}
	if nextToken != "" {
		out["NextToken"] = nextToken
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) describeParameters(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ParameterFilters []parameterStringFilter `json:"ParameterFilters"`
		MaxResults       *int                    `json:"MaxResults"`
		NextToken        string                  `json:"NextToken"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}

	offset, err := ParsePathPageToken(req.NextToken)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"InvalidNextToken",
			"The token is not valid.",
			http.StatusBadRequest,
			nil,
		))
		return
	}

	maxResults := defaultPathPageSize
	if req.MaxResults != nil && *req.MaxResults > 0 {
		maxResults = ClampPathMaxResults(*req.MaxResults)
	}
	if maxResults > 50 {
		maxResults = 50
	}

	ctx := context.Background()
	names, err := h.Store.ListParameterNames(ctx)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list parameters"))
		return
	}

	var matched []map[string]any
	for _, name := range names {
		meta, ok := h.loadParameterMetadata(ctx, name)
		if !ok {
			continue
		}
		if !MatchDescribeFilters(meta, req.ParameterFilters) {
			continue
		}
		matched = append(matched, meta)
	}

	sort.Slice(matched, func(i, j int) bool {
		ni, _ := matched[i]["Name"].(string)
		nj, _ := matched[j]["Name"].(string)
		return ni < nj
	})

	page, nextToken := paginateMetadata(matched, offset, maxResults)
	out := map[string]any{"Parameters": page}
	if nextToken != "" {
		out["NextToken"] = nextToken
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) listTagsForResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req struct {
		ResourceType string `json:"ResourceType"`
		ResourceID   string `json:"ResourceId"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if fault, ok := validateParameterTagRequest(req.ResourceType, req.ResourceID, false); !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}

	ctx := context.Background()
	p, fault, ok := h.loadParameterForTagging(ctx, req.ResourceID)
	if !ok {
		writeServiceError(w, op.Protocol, fault)
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"TagList": apiTagsFromJSON(p.TagsJSON),
	})
}

func paginateMetadata(items []map[string]any, offset, maxResults int) (page []map[string]any, nextToken string) {
	if offset >= len(items) {
		return []map[string]any{}, ""
	}
	end := offset + maxResults
	if end > len(items) {
		end = len(items)
	}
	page = items[offset:end]
	if end < len(items) {
		nextToken = EncodePathPageToken(end)
	}
	return page, nextToken
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
