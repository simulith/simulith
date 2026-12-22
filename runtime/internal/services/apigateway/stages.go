package apigateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

type createStageRequest struct {
	StageName    string `json:"stageName"`
	DeploymentID string `json:"deploymentId"`
}

type stageResponse struct {
	StageName    string `json:"stageName"`
	DeploymentID string `json:"deploymentId"`
	CreatedDate  float64 `json:"createdDate"`
}

func (h *Handler) createStage(w http.ResponseWriter, r *http.Request, restAPIID string) {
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
	var req createStageRequest
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, http.StatusBadRequest, "BadRequestException", "invalid request body")
			return
		}
	}
	req.StageName = strings.TrimSpace(req.StageName)
	req.DeploymentID = strings.TrimSpace(req.DeploymentID)
	if req.StageName == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "stageName is required")
		return
	}
	if req.DeploymentID == "" {
		writeError(w, http.StatusBadRequest, "BadRequestException", "deploymentId is required")
		return
	}

	now := time.Now().UTC()
	stage := state.APIGatewayStage{
		RestAPIID:    restAPIID,
		StageName:    req.StageName,
		DeploymentID: req.DeploymentID,
		CreatedAt:    now,
	}
	if err := h.Store.CreateStage(r.Context(), stage); err != nil {
		if errors.Is(err, state.ErrDeploymentNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Deployment identifier specified")
			return
		}
		if errors.Is(err, state.ErrStageExists) {
			writeError(w, http.StatusConflict, "ConflictException", "Stage already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, stageResponse{
		StageName:    stage.StageName,
		DeploymentID: stage.DeploymentID,
		CreatedDate:  apiGatewayUnixSeconds(stage.CreatedAt),
	})
}
