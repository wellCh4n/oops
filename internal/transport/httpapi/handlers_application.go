package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

func (h *Handler) listApplications(w http.ResponseWriter, r *http.Request) {
	if h.deps.Applications == nil {
		writeError(w, missingService("Application service"))
		return
	}
	page, err := h.deps.Applications.GetApplicationsPage(
		r.Context(),
		urlParam(r, "namespace"),
		queryString(r, "keyword"),
		queryInt(r, "page", 1),
		queryInt(r, "size", 10),
		currentPrincipal(r).UserID,
		queryBool(r, "ownerOnly", false),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, convertPage(page, newApplicationResponse))
}

func (h *Handler) activeDeployments(w http.ResponseWriter, r *http.Request) {
	if h.deps.Pipelines == nil {
		writeError(w, missingService("Pipeline service"))
		return
	}
	list, err := h.deps.Pipelines.GetActiveDeployments(r.Context(), urlParam(r, "namespace"))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]activeDeploymentResponse, 0, len(list))
	for _, item := range list {
		out = append(out, newActiveDeploymentResponse(item))
	}
	writeSuccess(w, out)
}

func (h *Handler) getApplication(w http.ResponseWriter, r *http.Request) {
	if h.deps.Applications == nil {
		writeError(w, missingService("Application service"))
		return
	}
	view, err := h.deps.Applications.GetApplicationView(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	if view == nil {
		writeSuccess[*applicationResponse](w, nil)
		return
	}
	writeSuccess(w, newApplicationResponse(*view))
}

func (h *Handler) createApplication(w http.ResponseWriter, r *http.Request) {
	var cmd service.ApplicationProfileCommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	id, err := h.deps.Applications.CreateApplication(r.Context(), urlParam(r, "namespace"), cmd, currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, id)
}

func (h *Handler) updateApplication(w http.ResponseWriter, r *http.Request) {
	var cmd service.ApplicationProfileCommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Applications.UpdateApplication(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) deleteApplication(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Applications.DeleteApplication(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), currentPrincipal(r).UserID); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) migrateNamespace(w http.ResponseWriter, r *http.Request) {
	var req namespaceMigrationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.deps.NamespaceMigrations.MigrateNamespace(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), req.TargetNamespace, currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, result)
}

func (h *Handler) getBuildConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.deps.Applications.GetBuildConfig(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newBuildConfigResponse(cfg))
}

func (h *Handler) updateBuildConfig(w http.ResponseWriter, r *http.Request) {
	var cmd service.BuildConfigInput
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Applications.UpdateBuildConfig(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) listBranches(w http.ResponseWriter, r *http.Request) {
	if h.deps.GitBranches == nil {
		writeError(w, missingService("Git branch service"))
		return
	}
	branches, err := h.deps.GitBranches.ListBranches(
		r.Context(),
		urlParam(r, "namespace"),
		urlParam(r, "name"),
		queryString(r, "environment"),
		queryString(r, "branch"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, branches)
}

func (h *Handler) getBranchCommit(w http.ResponseWriter, r *http.Request) {
	if h.deps.GitBranches == nil {
		writeError(w, missingService("Git branch service"))
		return
	}
	branch, err := h.deps.GitBranches.GetBranchCommit(
		r.Context(),
		urlParam(r, "namespace"),
		urlParam(r, "name"),
		queryString(r, "environment"),
		queryString(r, "branch"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, branch)
}

func (h *Handler) getRuntimeSpec(w http.ResponseWriter, r *http.Request) {
	spec, err := h.deps.Applications.GetRuntimeSpec(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newRuntimeSpecResponse(spec))
}

func (h *Handler) updateRuntimeSpec(w http.ResponseWriter, r *http.Request) {
	var cmd service.RuntimeSpecInput
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Applications.UpdateRuntimeSpec(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) getExpertConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.deps.Applications.GetExpertConfig(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newExpertConfigResponse(cfg))
}

func (h *Handler) updateExpertConfig(w http.ResponseWriter, r *http.Request) {
	var cmd service.ExpertConfigInput
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Applications.UpdateExpertConfig(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) getApplicationResources(w http.ResponseWriter, r *http.Request) {
	resources, err := h.deps.Applications.GetApplicationResources(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, resources)
}

func (h *Handler) getApplicationMetrics(w http.ResponseWriter, r *http.Request) {
	metrics, err := h.deps.Applications.GetApplicationMetrics(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, metrics)
}

func (h *Handler) getApplicationMetricsHistory(w http.ResponseWriter, r *http.Request) {
	if h.deps.MetricHistory == nil {
		writeError(w, missingService("Metric history service"))
		return
	}
	history, err := h.deps.MetricHistory.GetHistory(
		r.Context(),
		urlParam(r, "namespace"),
		urlParam(r, "name"),
		queryString(r, "environment"),
		queryString(r, "range"),
		queryString(r, "agg"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, history)
}

func (h *Handler) getApplicationEnvironments(w http.ResponseWriter, r *http.Request) {
	bindings, err := h.deps.Applications.GetEnvironments(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]environmentBindingResponse, 0, len(bindings))
	for _, binding := range bindings {
		out = append(out, newEnvironmentBindingResponse(binding))
	}
	writeSuccess(w, out)
}

func (h *Handler) updateApplicationEnvironments(w http.ResponseWriter, r *http.Request) {
	var bindings []service.EnvironmentBindingInput
	if err := decodeJSON(r, &bindings); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Applications.UpdateEnvironments(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), bindings); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) getLastSuccessfulPipeline(w http.ResponseWriter, r *http.Request) {
	last, err := h.deps.Pipelines.GetLastSuccessfulPipeline(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, last)
}

func (h *Handler) getServiceConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.deps.Applications.GetServiceConfig(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newServiceConfigResponse(cfg))
}

func (h *Handler) updateServiceConfig(w http.ResponseWriter, r *http.Request) {
	var cmd service.ServiceConfigInput
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Applications.UpdateServiceConfig(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), cmd); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) checkServiceHost(w http.ResponseWriter, r *http.Request) {
	conflict, err := h.deps.Applications.FindHostConflict(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "host"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, conflict)
}

func (h *Handler) getClusterDomain(w http.ResponseWriter, r *http.Request) {
	view, err := h.deps.Applications.GetClusterDomain(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, view)
}

func (h *Handler) getApplicationStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.deps.Applications.GetApplicationStatus(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, status)
}

func (h *Handler) watchApplicationStatus(w http.ResponseWriter, r *http.Request) {
	h.serveSSE(w, r, func(ctx context.Context, sink domain.EventStreamSink) (io.Closer, error) {
		return h.deps.Applications.WatchApplicationStatus(ctx, urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"), sink)
	})
}

func (h *Handler) getApplicationEvents(w http.ResponseWriter, r *http.Request) {
	since, err := parseOptionalInstant(queryString(r, "since"))
	if err != nil {
		writeError(w, apperr.New("Invalid since timestamp"))
		return
	}
	limit := 0
	if parsed := queryOptionalInt(r, "limit"); parsed != nil {
		limit = *parsed
	}
	events, err := h.deps.Applications.GetApplicationEvents(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"), since, limit)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, events)
}

func (h *Handler) getCurrentImage(w http.ResponseWriter, r *http.Request) {
	image, err := h.deps.Applications.GetCurrentImage(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, image)
}

func (h *Handler) streamPodLog(w http.ResponseWriter, r *http.Request) {
	h.serveSSE(w, r, func(ctx context.Context, sink domain.EventStreamSink) (io.Closer, error) {
		return h.deps.Applications.StreamPodLog(ctx, urlParam(r, "namespace"), urlParam(r, "pod"), queryString(r, "environment"), r.Header.Get("Last-Event-ID"), sink)
	})
}

func (h *Handler) downloadPodLog(w http.ResponseWriter, r *http.Request) {
	since, err := parseOptionalInstant(queryString(r, "since"))
	if err != nil {
		writeError(w, apperr.New("Invalid since timestamp"))
		return
	}
	until, err := parseOptionalInstant(queryString(r, "until"))
	if err != nil {
		writeError(w, apperr.New("Invalid until timestamp"))
		return
	}
	pod := urlParam(r, "pod")
	fileName := pod + "_" + stampForFileName(since) + "_" + stampForFileName(until) + ".log"
	var sinceTime, untilTime time.Time
	if since != nil {
		sinceTime = *since
	}
	if until != nil {
		untilTime = *until
	}
	headers := http.Header{
		"Content-Type":        {"text/plain;charset=UTF-8"},
		"Content-Disposition": {contentDisposition(fileName)},
	}
	sw := newStreamDownloadWriter(w, headers, false)
	if err := h.deps.Applications.DownloadPodLog(r.Context(), urlParam(r, "namespace"), pod, queryString(r, "environment"), sinceTime, untilTime, sw); err != nil {
		if !sw.Committed() {
			writeError(w, err)
		} else if r.Context().Err() == nil {
			slog.Warn("Pod log download stream interrupted", "namespace", urlParam(r, "namespace"), "pod", pod, "error", err)
		}
		return
	}
	if err := sw.Finish(); err != nil && r.Context().Err() == nil {
		slog.Warn("Failed to finish pod log download stream", "namespace", urlParam(r, "namespace"), "pod", pod, "error", err)
	}
}

func (h *Handler) getPodLogRetention(w http.ResponseWriter, r *http.Request) {
	retention, err := h.deps.Applications.GetPodLogRetention(r.Context(), urlParam(r, "namespace"), urlParam(r, "pod"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, retention)
}

func (h *Handler) restartPod(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Applications.RestartPod(r.Context(), urlParam(r, "namespace"), urlParam(r, "name"), urlParam(r, "pod"), queryString(r, "environment")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}
