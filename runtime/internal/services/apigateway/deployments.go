package apigateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

type createDeploymentRequest struct {
	Description string `json:"description"`
}

type deploymentResponse struct {
	ID          string `json:"id"`
	Description string `json:"description,omitempty"`
	CreatedDate float64 `json:"createdDate"`
}

func (h *Handler) createDeployment(w http.ResponseWriter, r *http.Request, restAPIID string) {
	if _, err := h.Store.GetRestAPI(r.Context(), restAPIID); err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Rest API identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BadRequestException", "unable to read request body")
		return
	}
	var req createDeploymentRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}

	id, err := newRestAPIID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", "failed to generate deployment id")
		return
	}
	now := time.Now().UTC()
	dep := state.APIGatewayDeployment{
		ID:          id,
		RestAPIID:   restAPIID,
		Description: req.Description,
		CreatedAt:   now,
	}
	if err := h.Store.CreateDeployment(r.Context(), dep); err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, deploymentResponse{
		ID:          dep.ID,
		Description: dep.Description,
		CreatedDate: apiGatewayUnixSeconds(dep.CreatedAt),
	})
}
