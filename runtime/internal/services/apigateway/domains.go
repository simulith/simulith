package apigateway

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	v2DomainPrefix       = "/v2/domainnames"
	v1DomainPrefix       = "/domainnames"
	regionalHostedZoneID = "Z2OJLYMUO9EFXC"
	edgeHostedZoneID     = "Z2FDTNDATAQYW2"
)

type v2CreateDomainNameRequest struct {
	DomainName                 string `json:"DomainName"`
	DomainNameConfigurations   []v2DomainNameConfiguration `json:"DomainNameConfigurations"`
}

type v2DomainNameConfiguration struct {
	CertificateArn string `json:"CertificateArn"`
	EndpointType   string `json:"EndpointType"`
	SecurityPolicy string `json:"SecurityPolicy"`
}

type v2CreateApiMappingRequest struct {
	APIMappingKey string `json:"ApiMappingKey"`
	ApiId         string `json:"ApiId"`
	Stage         string `json:"Stage"`
}

type v2UpdateApiMappingRequest struct {
	APIMappingKey string `json:"ApiMappingKey"`
	ApiId         string `json:"ApiId"`
	Stage         string `json:"Stage"`
}

type v1CreateDomainNameRequest struct {
	CertificateArn        string                    `json:"certificateArn"`
	DomainName            string                    `json:"domainName"`
	EndpointConfiguration *v1EndpointConfiguration `json:"endpointConfiguration"`
	SecurityPolicy        string                    `json:"securityPolicy"`
}

type v1EndpointConfiguration struct {
	Types []string `json:"types"`
}

type v1CreateBasePathMappingRequest struct {
	BasePath  string `json:"basePath"`
	DomainName string `json:"domainName"`
	RestApiId string `json:"restApiId"`
	Stage     string `json:"stage"`
}

func parseV2DomainPath(path string) (domainName, tail string, ok bool) {
	path = strings.TrimRight(path, "/")
	if !strings.HasPrefix(path, v2DomainPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, v2DomainPrefix)
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		return "", "", true
	}
	parts := strings.Split(rest, "/")
	domainName = strings.ToLower(parts[0])
	if len(parts) == 1 {
		return domainName, "", true
	}
	tail = strings.Join(parts[1:], "/")
	return domainName, tail, true
}

func parseV1DomainPath(path string) (domainName, tail string, ok bool) {
	path = strings.TrimRight(path, "/")
	if !strings.HasPrefix(path, v1DomainPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(path, v1DomainPrefix)
	rest = strings.TrimPrefix(rest, "/")
	if rest == "" {
		return "", "", true
	}
	parts := strings.Split(rest, "/")
	domainName = strings.ToLower(parts[0])
	if len(parts) == 1 {
		return domainName, "", true
	}
	tail = strings.Join(parts[1:], "/")
	return domainName, tail, true
}

func newRegionalDomainTarget(region string) string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return "d-" + hex.EncodeToString(buf) + ".execute-api." + region + ".amazonaws.com"
}

func (h *Handler) createV2DomainName(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	var req v2CreateDomainNameRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	domainName := strings.ToLower(strings.TrimSpace(req.DomainName))
	if domainName == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "domain name is required")
		return
	}
	cfg := v2DomainNameConfiguration{EndpointType: "REGIONAL", SecurityPolicy: "TLS_1_2"}
	if len(req.DomainNameConfigurations) > 0 {
		cfg = req.DomainNameConfigurations[0]
	}
	endpointType := strings.ToUpper(strings.TrimSpace(cfg.EndpointType))
	if endpointType == "" {
		endpointType = "REGIONAL"
	}
	securityPolicy := strings.TrimSpace(cfg.SecurityPolicy)
	if securityPolicy == "" {
		securityPolicy = "TLS_1_2"
	}
	domain := state.APIGatewayDomainName{
		DomainName:           domainName,
		EndpointType:         endpointType,
		CertificateARN:       strings.TrimSpace(cfg.CertificateArn),
		SecurityPolicy:       securityPolicy,
		RegionalDomainName:   newRegionalDomainTarget(h.Region),
		RegionalHostedZoneID: regionalHostedZoneID,
		DomainNameStatus:     "AVAILABLE",
		CreatedAt:            time.Now().UTC(),
	}
	if endpointType == "EDGE" {
		domain.DistributionDomainName = "d" + strings.ReplaceAll(domainName, ".", "") + ".cloudfront.net"
		domain.DistributionHostedZoneID = edgeHostedZoneID
	}
	if err := h.Store.PutDomainName(r.Context(), domain); err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to create domain name")
		return
	}
	writeJSON(w, http.StatusCreated, toV2DomainNameResponse(domain))
}

func (h *Handler) listV2DomainNames(w http.ResponseWriter, r *http.Request) {
	domains, err := h.Store.ListDomainNames(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to list domain names")
		return
	}
	items := make([]map[string]any, 0, len(domains))
	for _, d := range domains {
		items = append(items, toV2DomainNameResponse(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"Items": items})
}

func (h *Handler) listV1DomainNames(w http.ResponseWriter, r *http.Request) {
	domains, err := h.Store.ListDomainNames(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to list domain names")
		return
	}
	items := make([]map[string]any, 0, len(domains))
	for _, d := range domains {
		items = append(items, toV1DomainNameResponse(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getV2DomainName(w http.ResponseWriter, r *http.Request, domainName string) {
	domain, err := h.Store.GetDomainName(r.Context(), strings.ToLower(domainName))
	if err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to get domain name")
		return
	}
	writeJSON(w, http.StatusOK, toV2DomainNameResponse(domain))
}

func (h *Handler) deleteV2DomainName(w http.ResponseWriter, r *http.Request, domainName string) {
	if err := h.Store.DeleteDomainName(r.Context(), strings.ToLower(domainName)); err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to delete domain name")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getV2ApiMappings(w http.ResponseWriter, r *http.Request, domainName string) {
	if _, err := h.Store.GetDomainName(r.Context(), domainName); err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to get api mappings")
		return
	}
	mappings, err := h.Store.ListAPIMappings(r.Context(), domainName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to list api mappings")
		return
	}
	items := make([]map[string]any, 0, len(mappings))
	for _, m := range mappings {
		items = append(items, toV2ApiMappingResponse(m))
	}
	writeJSON(w, http.StatusOK, map[string]any{"Items": items})
}

func (h *Handler) createV2ApiMapping(w http.ResponseWriter, r *http.Request, domainName string) {
	if _, err := h.Store.GetDomainName(r.Context(), domainName); err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to create api mapping")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	var req v2CreateApiMappingRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	apiID := strings.TrimSpace(req.ApiId)
	if apiID == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "api id is required")
		return
	}
	id, err := newAPIGatewayID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to generate api mapping id")
		return
	}
	mapping := state.APIGatewayApiMapping{
		APIMappingID:  id,
		DomainName:    strings.ToLower(domainName),
		APIID:         apiID,
		APIMappingKey: strings.TrimSpace(req.APIMappingKey),
		Stage:         strings.TrimSpace(req.Stage),
	}
	if err := h.Store.CreateAPIMapping(r.Context(), mapping); err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to create api mapping")
		return
	}
	writeJSON(w, http.StatusCreated, toV2ApiMappingResponse(mapping))
}

func (h *Handler) updateV2ApiMapping(w http.ResponseWriter, r *http.Request, domainName, apiMappingID string) {
	existing, err := h.Store.GetAPIMapping(r.Context(), domainName, apiMappingID)
	if err != nil {
		if errors.Is(err, state.ErrAPIMappingNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid API mapping identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to update api mapping")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	var req v2UpdateApiMappingRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	if v := strings.TrimSpace(req.ApiId); v != "" {
		existing.APIID = v
	}
	if req.APIMappingKey != "" {
		existing.APIMappingKey = strings.TrimSpace(req.APIMappingKey)
	}
	if v := strings.TrimSpace(req.Stage); v != "" {
		existing.Stage = v
	}
	if err := h.Store.UpdateAPIMapping(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to update api mapping")
		return
	}
	writeJSON(w, http.StatusOK, toV2ApiMappingResponse(existing))
}

func (h *Handler) deleteV2ApiMapping(w http.ResponseWriter, r *http.Request, domainName, apiMappingID string) {
	if err := h.Store.DeleteAPIMapping(r.Context(), domainName, apiMappingID); err != nil {
		if errors.Is(err, state.ErrAPIMappingNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid API mapping identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to delete api mapping")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createV1DomainName(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	var req v1CreateDomainNameRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	domainName := strings.ToLower(strings.TrimSpace(req.DomainName))
	if domainName == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "domain name is required")
		return
	}
	endpointType := "EDGE"
	if req.EndpointConfiguration != nil && len(req.EndpointConfiguration.Types) > 0 {
		endpointType = strings.ToUpper(req.EndpointConfiguration.Types[0])
	}
	securityPolicy := strings.TrimSpace(req.SecurityPolicy)
	if securityPolicy == "" {
		securityPolicy = "TLS_1_2"
	}
	domain := state.APIGatewayDomainName{
		DomainName:               domainName,
		EndpointType:             endpointType,
		CertificateARN:           strings.TrimSpace(req.CertificateArn),
		SecurityPolicy:           securityPolicy,
		DistributionDomainName:   "d" + strings.ReplaceAll(domainName, ".", "") + ".cloudfront.net",
		DistributionHostedZoneID: edgeHostedZoneID,
		DomainNameStatus:         "AVAILABLE",
		CreatedAt:                time.Now().UTC(),
	}
	if endpointType == "REGIONAL" {
		domain.RegionalDomainName = newRegionalDomainTarget(h.Region)
		domain.RegionalHostedZoneID = regionalHostedZoneID
	}
	if err := h.Store.PutDomainName(r.Context(), domain); err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to create domain name")
		return
	}
	writeJSON(w, http.StatusCreated, toV1DomainNameResponse(domain))
}

func (h *Handler) getV1DomainName(w http.ResponseWriter, r *http.Request, domainName string) {
	domain, err := h.Store.GetDomainName(r.Context(), strings.ToLower(domainName))
	if err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to get domain name")
		return
	}
	writeJSON(w, http.StatusOK, toV1DomainNameResponse(domain))
}

func (h *Handler) deleteV1DomainName(w http.ResponseWriter, r *http.Request, domainName string) {
	if err := h.Store.DeleteDomainName(r.Context(), strings.ToLower(domainName)); err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to delete domain name")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) createV1BasePathMapping(w http.ResponseWriter, r *http.Request, domainName string) {
	if _, err := h.Store.GetDomainName(r.Context(), domainName); err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to create base path mapping")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	var req v1CreateBasePathMappingRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
		return
	}
	mapping := state.APIGatewayBasePathMapping{
		DomainName: strings.ToLower(domainName),
		BasePath:   strings.TrimSpace(req.BasePath),
		RestAPIID:  strings.TrimSpace(req.RestApiId),
		Stage:      strings.TrimSpace(req.Stage),
	}
	if mapping.RestAPIID == "" || mapping.Stage == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "restApiId and stage are required")
		return
	}
	if err := h.Store.PutBasePathMapping(r.Context(), mapping); err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to create base path mapping")
		return
	}
	writeJSON(w, http.StatusCreated, toV1BasePathMappingResponse(mapping))
}

func (h *Handler) getV1BasePathMappings(w http.ResponseWriter, r *http.Request, domainName string) {
	if _, err := h.Store.GetDomainName(r.Context(), domainName); err != nil {
		if errors.Is(err, state.ErrDomainNameNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid domain name identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to get base path mappings")
		return
	}
	mappings, err := h.Store.ListBasePathMappings(r.Context(), domainName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to list base path mappings")
		return
	}
	items := make([]map[string]any, 0, len(mappings))
	for _, m := range mappings {
		items = append(items, toV1BasePathMappingResponse(m))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func toV2DomainNameResponse(domain state.APIGatewayDomainName) map[string]any {
	cfg := map[string]any{
		"ApiGatewayDomainName": domain.RegionalDomainName,
		"CertificateArn":       domain.CertificateARN,
		"DomainNameStatus":     domain.DomainNameStatus,
		"EndpointType":         domain.EndpointType,
		"HostedZoneId":         domain.RegionalHostedZoneID,
		"SecurityPolicy":       domain.SecurityPolicy,
	}
	if domain.EndpointType == "EDGE" {
		cfg["ApiGatewayDomainName"] = domain.DistributionDomainName
		cfg["HostedZoneId"] = domain.DistributionHostedZoneID
	}
	return map[string]any{
		"DomainName":                 domain.DomainName,
		"DomainNameConfigurations":   []map[string]any{cfg},
	}
}

func toV1DomainNameResponse(domain state.APIGatewayDomainName) map[string]any {
	resp := map[string]any{
		"domainName":     domain.DomainName,
		"certificateArn": domain.CertificateARN,
		"securityPolicy": domain.SecurityPolicy,
		"domainNameStatus": domain.DomainNameStatus,
	}
	if domain.EndpointType == "EDGE" {
		resp["distributionDomainName"] = domain.DistributionDomainName
		resp["distributionHostedZoneId"] = domain.DistributionHostedZoneID
		resp["endpointConfiguration"] = map[string]any{"types": []string{"EDGE"}}
	} else {
		resp["regionalDomainName"] = domain.RegionalDomainName
		resp["regionalHostedZoneId"] = domain.RegionalHostedZoneID
		resp["endpointConfiguration"] = map[string]any{"types": []string{"REGIONAL"}}
	}
	return resp
}

func toV2ApiMappingResponse(mapping state.APIGatewayApiMapping) map[string]any {
	return map[string]any{
		"ApiMappingId":  mapping.APIMappingID,
		"ApiId":         mapping.APIID,
		"ApiMappingKey": mapping.APIMappingKey,
		"Stage":         mapping.Stage,
	}
}

func toV1BasePathMappingResponse(mapping state.APIGatewayBasePathMapping) map[string]any {
	resp := map[string]any{
		"domainName": mapping.DomainName,
		"restApiId":  mapping.RestAPIID,
		"stage":      mapping.Stage,
	}
	if mapping.BasePath != "" {
		resp["basePath"] = mapping.BasePath
	}
	return resp
}

func newAPIGatewayID() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (h *Handler) routeDomainRequest(w http.ResponseWriter, r *http.Request) bool {
	if domainName, tail, ok := parseV2DomainPath(r.URL.Path); ok {
		switch {
		case r.Method == http.MethodPost && domainName == "":
			h.createV2DomainName(w, r)
			return true
		case r.Method == http.MethodGet && domainName == "":
			h.listV2DomainNames(w, r)
			return true
		case r.Method == http.MethodGet && domainName != "" && tail == "":
			h.getV2DomainName(w, r, domainName)
			return true
		case r.Method == http.MethodDelete && domainName != "" && tail == "":
			h.deleteV2DomainName(w, r, domainName)
			return true
		case r.Method == http.MethodGet && strings.EqualFold(tail, "apimappings"):
			h.getV2ApiMappings(w, r, domainName)
			return true
		case r.Method == http.MethodPost && strings.EqualFold(tail, "apimappings"):
			h.createV2ApiMapping(w, r, domainName)
			return true
		case r.Method == http.MethodPatch && strings.HasPrefix(strings.ToLower(tail), "apimappings/"):
			apiMappingID := strings.TrimPrefix(tail, "apimappings/")
			apiMappingID = strings.TrimPrefix(apiMappingID, "Apimappings/")
			h.updateV2ApiMapping(w, r, domainName, apiMappingID)
			return true
		case r.Method == http.MethodDelete && strings.HasPrefix(strings.ToLower(tail), "apimappings/"):
			apiMappingID := strings.TrimPrefix(tail, "apimappings/")
			apiMappingID = strings.TrimPrefix(apiMappingID, "Apimappings/")
			h.deleteV2ApiMapping(w, r, domainName, apiMappingID)
			return true
		}
	}
	if domainName, tail, ok := parseV1DomainPath(r.URL.Path); ok {
		switch {
		case r.Method == http.MethodPost && domainName == "":
			h.createV1DomainName(w, r)
			return true
		case r.Method == http.MethodGet && domainName == "":
			h.listV1DomainNames(w, r)
			return true
		case r.Method == http.MethodGet && domainName != "" && tail == "":
			h.getV1DomainName(w, r, domainName)
			return true
		case r.Method == http.MethodDelete && domainName != "" && tail == "":
			h.deleteV1DomainName(w, r, domainName)
			return true
		case r.Method == http.MethodPost && strings.EqualFold(tail, "basepathmappings"):
			h.createV1BasePathMapping(w, r, domainName)
			return true
		case r.Method == http.MethodGet && strings.EqualFold(tail, "basepathmappings"):
			h.getV1BasePathMappings(w, r, domainName)
			return true
		}
	}
	return false
}
