package apigateway

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const restAPIIDChars = "0123456789abcdefghijklmnopqrstuvwxyz"

type createRestAPIRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type endpointConfigurationResponse struct {
	Types []string `json:"types"`
}

type restAPIResponse struct {
	ID                    string                        `json:"id"`
	Name                  string                        `json:"name"`
	Description           string                        `json:"description,omitempty"`
	CreatedDate           float64                       `json:"createdDate"`
	RootResourceID        string                        `json:"rootResourceId,omitempty"`
	APIKeySource          string                        `json:"apiKeySource"`
	EndpointConfiguration endpointConfigurationResponse `json:"endpointConfiguration"`
	ExecutionArn          string                        `json:"executionArn,omitempty"`
}

type getRestAPIsResponse struct {
	Item  []restAPIResponse `json:"item"`
	Items []restAPIResponse `json:"items"`
}

func newRestAPIID() (string, error) {
	buf := make([]byte, 10)
	max := big.NewInt(int64(len(restAPIIDChars)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = restAPIIDChars[n.Int64()]
	}
	return string(buf), nil
}

func apiGatewayUnixSeconds(t time.Time) float64 {
	return float64(t.UTC().Unix())
}

func toRestAPIResponse(api state.RestAPI) restAPIResponse {
	resp := restAPIResponse{
		ID:           api.ID,
		Name:         api.Name,
		CreatedDate:  apiGatewayUnixSeconds(api.CreatedAt),
		APIKeySource: "HEADER",
		EndpointConfiguration: endpointConfigurationResponse{
			Types: []string{"REGIONAL"},
		},
		ExecutionArn: fmt.Sprintf("arn:aws:execute-api:%s:000000000000:%s", defaultRegion, api.ID),
	}
	if api.RootResourceID != "" {
		resp.RootResourceID = api.RootResourceID
	}
	if api.Description != "" {
		resp.Description = api.Description
	}
	return resp
}

func (h *Handler) createRestAPI(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "unable to read request body")
		return
	}
	var req createRestAPIRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "name is required")
		return
	}

	id, err := newRestAPIID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to generate rest api id")
		return
	}
	now := time.Now().UTC()
	api := state.RestAPI{
		ID:          id,
		Name:        req.Name,
		Description: req.Description,
		CreatedAt:   now,
	}
	if err := h.Store.CreateRestAPI(r.Context(), api); err != nil {
		if errors.Is(err, state.ErrRestAPIExists) {
			writeError(w, http.StatusConflict, "ConflictException", "rest api already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	created, err := h.Store.GetRestAPI(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toRestAPIResponse(created))
}

func (h *Handler) getRestAPIs(w http.ResponseWriter, r *http.Request) {
	apis, err := h.Store.ListRestAPIs(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	items := make([]restAPIResponse, 0, len(apis))
	for _, api := range apis {
		items = append(items, toRestAPIResponse(api))
	}
	writeJSON(w, http.StatusOK, getRestAPIsResponse{Item: items, Items: items})
}

func (h *Handler) getRestAPI(w http.ResponseWriter, r *http.Request, id string) {
	api, err := h.Store.GetRestAPI(r.Context(), id)
	if err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Rest API identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toRestAPIResponse(api))
}

func (h *Handler) deleteRestAPI(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.Store.DeleteRestAPI(r.Context(), id); err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Rest API identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
