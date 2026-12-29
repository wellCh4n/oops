package httpapi

import (
	"context"
	"io"
	"net/http"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

func (h *Handler) listPipelines(w http.ResponseWriter, r *http.Request) {
	if h.deps.Pipelines == nil {
		writeError(w, missingService("Pipeline service"))
		return
	}
	operatorID := ""
	if queryBool(r, "mine", false) {
		operatorID = currentPrincipal(r).UserID
	}
	page, err := h.deps.Pipelines.GetPipelinesPage(
		r.Context(),
		urlParam(r, "namespace"),
		urlParam(r, "name"),
		queryString(r, "environment"),
		operatorID,
		queryInt(r, "page", 1),
		queryInt(r, "size", 10),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, convertPage(page, newPipelineResponse))
}

func (h *Handler) getPipeline(w http.ResponseWriter, r *http.Request) {
	view, err := h.deps.Pipelines.GetPipelineDetail(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	if view == nil {
		writeSuccess[*pipelineResponse](w, nil)
		return
	}
	writeSuccess(w, newPipelineResponse(*view))
}

func (h *Handler) watchPipelineSteps(w http.ResponseWriter, r *http.Request) {
	h.serveSSE(w, r, func(ctx context.Context, sink domain.EventStreamSink) (io.Closer, error) {
		return h.deps.Pipelines.WatchPipelineSteps(ctx, urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "id"), sink)
	})
}

func (h *Handler) streamPipelineLog(w http.ResponseWriter, r *http.Request) {
	h.serveSSE(w, r, func(ctx context.Context, sink domain.EventStreamSink) (io.Closer, error) {
		return h.deps.Pipelines.StreamPipelineStepLog(
			ctx,
			urlParam(r, "namespace"),
			urlParam(r, "name"),
			urlParam(r, "id"),
			queryString(r, "container"),
			r.Header.Get("Last-Event-ID"),
			sink,
		)
	})
}

func (h *Handler) stopPipeline(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Pipelines.StopPipeline(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "id"), currentPrincipal(r).UserID); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) deployPipeline(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Pipelines.DeployPipeline(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "id"), currentPrincipal(r).UserID); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) rollbackPipeline(w http.ResponseWriter, r *http.Request) {
	id, err := h.deps.Pipelines.Rollback(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "id"), currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, id)
}

func (h *Handler) adjustRollout(w http.ResponseWriter, r *http.Request) {
	var req rolloutAdjustRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.TargetReplicas == nil {
		writeError(w, apperr.New("targetReplicas is required"))
		return
	}
	view, err := h.deps.Pipelines.AdjustRollout(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "id"), *req.TargetReplicas, currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	if view == nil {
		writeSuccess[*pipelineResponse](w, nil)
		return
	}
	writeSuccess(w, newPipelineResponse(*view))
}

func (h *Handler) deployApplication(w http.ResponseWriter, r *http.Request) {
	if h.deps.Deployments == nil {
		writeError(w, missingService("Deployment service"))
		return
	}
	var cmd service.DeployCommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	id, err := h.deps.Deployments.DeployApplication(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd, currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, id)
}

func (h *Handler) createBuildSourceUpload(w http.ResponseWriter, r *http.Request) {
	if h.deps.ObjectStorage == nil {
		writeError(w, missingService("Object storage"))
		return
	}
	var cmd domain.ObjectStorageUploadCommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.deps.ObjectStorage.CreateUpload(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, result)
}

func (h *Handler) getConfigMaps(w http.ResponseWriter, r *http.Request) {
	if h.deps.ConfigMaps == nil {
		writeError(w, missingService("ConfigMap service"))
		return
	}
	items, err := h.deps.ConfigMaps.GetConfigMaps(r.Context(), urlParam(r, "namespace"), urlParam(r, "applicationName"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, items)
}

func (h *Handler) updateConfigMaps(w http.ResponseWriter, r *http.Request) {
	var items []domain.UpdateConfigMapCommand
	if err := decodeJSON(r, &items); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.ConfigMaps.UpdateConfigMap(r.Context(), urlParam(r, "namespace"), urlParam(r, "applicationName"), queryString(r, "environment"), items); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}
