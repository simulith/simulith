package apigateway

import (
	"errors"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/state"
)

type getResourcesResponse struct {
	Item  []resourceResponse `json:"item"`
	Items []resourceResponse `json:"items"`
	Position string             `json:"position,omitempty"`
}

func (h *Handler) getResources(w http.ResponseWriter, r *http.Request, restAPIID string) {
	if _, err := h.Store.GetRestAPI(r.Context(), restAPIID); err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Rest API identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	resources, err := h.Store.ListResources(r.Context(), restAPIID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	items := make([]resourceResponse, 0, len(resources))
	for _, res := range resources {
		items = append(items, toResourceResponse(res))
	}
	writeJSON(w, http.StatusOK, getResourcesResponse{Item: items, Items: items})
}

func (h *Handler) getResource(w http.ResponseWriter, r *http.Request, restAPIID, resourceID string) {
	res, err := h.Store.GetResource(r.Context(), restAPIID, resourceID)
	if err != nil {
		if errors.Is(err, state.ErrResourceNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Resource identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(res))
}

func (h *Handler) getMethod(w http.ResponseWriter, r *http.Request, restAPIID, resourceID, httpMethod string) {
	method, err := h.Store.GetMethod(r.Context(), restAPIID, resourceID, httpMethod)
	if err != nil {
		if errors.Is(err, state.ErrMethodNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Method identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toMethodResponse(method))
}

func (h *Handler) getIntegration(w http.ResponseWriter, r *http.Request, restAPIID, resourceID, httpMethod string) {
	integration, err := h.Store.GetIntegration(r.Context(), restAPIID, resourceID, httpMethod)
	if err != nil {
		if errors.Is(err, state.ErrIntegrationNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Integration identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toIntegrationResponse(integration))
}

func (h *Handler) getDeployment(w http.ResponseWriter, r *http.Request, restAPIID, deploymentID string) {
	dep, err := h.Store.GetDeployment(r.Context(), restAPIID, deploymentID)
	if err != nil {
		if errors.Is(err, state.ErrDeploymentNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Deployment identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, deploymentResponse{
		ID:          dep.ID,
		Description: dep.Description,
		CreatedDate: apiGatewayUnixSeconds(dep.CreatedAt),
	})
}

func (h *Handler) getStage(w http.ResponseWriter, r *http.Request, restAPIID, stageName string) {
	stage, err := h.Store.GetStage(r.Context(), restAPIID, stageName)
	if err != nil {
		if errors.Is(err, state.ErrStageNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Stage identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stageResponse{
		StageName:    stage.StageName,
		DeploymentID: stage.DeploymentID,
		CreatedDate:  apiGatewayUnixSeconds(stage.CreatedAt),
	})
}
