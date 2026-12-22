package apigateway

import (
	"errors"
	"net/http"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) deleteResource(w http.ResponseWriter, r *http.Request, restAPIID, resourceID string) {
	api, err := h.Store.GetRestAPI(r.Context(), restAPIID)
	if err != nil {
		if errors.Is(err, state.ErrRestAPINotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Rest API identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	if resourceID == api.RootResourceID {
		writeError(w, http.StatusBadRequest, "BadRequestException", "Cannot delete root resource")
		return
	}
	if err := h.Store.DeleteResource(r.Context(), restAPIID, resourceID); err != nil {
		if errors.Is(err, state.ErrResourceNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Resource identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteMethod(w http.ResponseWriter, r *http.Request, restAPIID, resourceID, httpMethod string) {
	if err := h.Store.DeleteMethod(r.Context(), restAPIID, resourceID, httpMethod); err != nil {
		if errors.Is(err, state.ErrMethodNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Method identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteIntegration(w http.ResponseWriter, r *http.Request, restAPIID, resourceID, httpMethod string) {
	if err := h.Store.DeleteIntegration(r.Context(), restAPIID, resourceID, httpMethod); err != nil {
		if errors.Is(err, state.ErrIntegrationNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Integration identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteDeployment(w http.ResponseWriter, r *http.Request, restAPIID, deploymentID string) {
	if err := h.Store.DeleteDeployment(r.Context(), restAPIID, deploymentID); err != nil {
		if errors.Is(err, state.ErrDeploymentNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Deployment identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) deleteStage(w http.ResponseWriter, r *http.Request, restAPIID, stageName string) {
	if err := h.Store.DeleteStage(r.Context(), restAPIID, stageName); err != nil {
		if errors.Is(err, state.ErrStageNotFound) {
			writeError(w, http.StatusNotFound, "NotFoundException", "Invalid Stage identifier specified")
			return
		}
		writeError(w, http.StatusInternalServerError, "InternalFailure", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
