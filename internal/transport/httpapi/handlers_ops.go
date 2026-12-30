package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

func (h *Handler) resolvePodEnv(w http.ResponseWriter, r *http.Request) (*domain.Environment, bool) {
	if h.deps.PodFiles == nil {
		writeError(w, missingService("Pod filesystem service"))
		return nil, false
	}
	env, err := h.deps.PodFiles.ResolveEnv(r.Context(), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return nil, false
	}
	return env, true
}

func resolvedContainer(r *http.Request, fallback string) string {
	container := strings.TrimSpace(queryString(r, "container"))
	if container == "" {
		return fallback
	}
	return container
}

func resolvedPath(r *http.Request) string {
	path := strings.TrimSpace(queryString(r, "path"))
	if path == "" {
		return "/"
	}
	return path
}

func (h *Handler) listPodFiles(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	entries, err := h.deps.PodFiles.ListDirectory(r.Context(), env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), resolvedPath(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, entries)
}

func (h *Handler) downloadPodFile(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	h.writeFileDownload(w, r, env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), queryString(r, "path"))
}

func (h *Handler) getPodFileContent(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	content, err := h.deps.PodFiles.ReadTextFile(r.Context(), env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), queryString(r, "path"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, fileContentResponse{Path: queryString(r, "path"), Content: content})
}

func (h *Handler) savePodFileContent(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	var req fileSaveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		writeError(w, apperr.New("Path is required"))
		return
	}
	if err := h.deps.PodFiles.WriteTextFile(r.Context(), env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), req.Path, req.Content); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) uploadPodFile(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	h.writeFileUpload(w, r, env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")))
}

func (h *Handler) deletePodFile(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	if err := h.deps.PodFiles.DeletePath(r.Context(), env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), queryString(r, "path")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) createPodDirectory(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	var req directoryCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		writeError(w, apperr.New("Path is required"))
		return
	}
	if err := h.deps.PodFiles.CreateDirectory(r.Context(), env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), req.Path); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) renamePodFile(w http.ResponseWriter, r *http.Request) {
	env, ok := h.resolvePodEnv(w, r)
	if !ok {
		return
	}
	var req fileRenameRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.FromPath) == "" || strings.TrimSpace(req.ToPath) == "" {
		writeError(w, apperr.New("fromPath and toPath are required"))
		return
	}
	if err := h.deps.PodFiles.RenamePath(r.Context(), env, urlParam(r, "namespace"), urlParam(r, "pod"), resolvedContainer(r, urlParam(r, "name")), req.FromPath, req.ToPath); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) writeFileDownload(w http.ResponseWriter, r *http.Request, env *domain.Environment, namespace, podName, container, filePath string) {
	fileSize, err := h.deps.PodFiles.GetFileSize(r.Context(), env, namespace, podName, container, filePath)
	if err != nil {
		writeError(w, err)
		return
	}
	maxDownload := h.deps.PodFiles.MaxDownloadSizeBytes()
	if fileSize > maxDownload {
		writeError(w, apperr.Newf("File too large: %d bytes (max %d MB)", fileSize, maxDownload/(1024*1024)))
		return
	}
	headers := http.Header{
		"Content-Type":        {"application/octet-stream"},
		"Content-Disposition": {contentDisposition(fileNameFromPath(filePath))},
		"Content-Length":      {strconv.FormatInt(fileSize, 10)},
	}
	sw := newStreamDownloadWriter(w, headers, true)
	if err := h.deps.PodFiles.StreamFile(r.Context(), env, namespace, podName, container, filePath, sw); err != nil {
		if !sw.Committed() {
			writeError(w, err)
		} else if r.Context().Err() == nil {
			slog.Warn("File download stream interrupted", "namespace", namespace, "pod", podName, "path", filePath, "error", err)
		}
		return
	}
	if err := sw.Finish(); err != nil && r.Context().Err() == nil {
		slog.Warn("Failed to finish file download stream", "namespace", namespace, "pod", podName, "path", filePath, "error", err)
	}
}

func (h *Handler) writeFileUpload(w http.ResponseWriter, r *http.Request, env *domain.Environment, namespace, podName, container string) {
	maxUpload := h.deps.PodFiles.MaxUploadSizeBytes()
	if maxUpload > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, apperr.Newf("File too large (max %d MB)", maxUpload/(1024*1024)))
			return
		}
		writeError(w, apperr.New("File is required"))
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	file, header, err := r.FormFile("file")
	if err != nil || header == nil {
		writeError(w, apperr.New("File is required"))
		return
	}
	defer file.Close()
	if header.Size == 0 {
		writeError(w, apperr.New("File is required"))
		return
	}
	if maxUpload > 0 && header.Size > maxUpload {
		writeError(w, apperr.Newf("File too large: %d bytes (max %d MB)", header.Size, maxUpload/(1024*1024)))
		return
	}
	targetPath, err := resolveUploadTargetPath(queryString(r, "path"), header.Filename)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.PodFiles.UploadFile(r.Context(), env, namespace, podName, container, targetPath, file); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) listIDEs(w http.ResponseWriter, r *http.Request) {
	if h.deps.IDEs == nil {
		writeError(w, apperr.New("IDE feature is disabled"))
		return
	}
	list, err := h.deps.IDEs.List(r.Context(), urlParam(r, "application"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, list)
}

func (h *Handler) defaultIDEConfig(w http.ResponseWriter, r *http.Request) {
	if h.deps.IDEs == nil {
		writeError(w, apperr.New("IDE feature is disabled"))
		return
	}
	cfg, err := h.deps.IDEs.GetDefaultConfig(r.Context(), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, cfg)
}

func (h *Handler) createIDE(w http.ResponseWriter, r *http.Request) {
	if h.deps.IDEs == nil {
		writeError(w, apperr.New("IDE feature is disabled"))
		return
	}
	var cmd domain.CreateIDECommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	id, err := h.deps.IDEs.Create(r.Context(), urlParam(r, "namespace"), urlParam(r, "application"), queryString(r, "environment"), cmd)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, id)
}

func (h *Handler) deleteIDE(w http.ResponseWriter, r *http.Request) {
	if h.deps.IDEs == nil {
		writeError(w, apperr.New("IDE feature is disabled"))
		return
	}
	if err := h.deps.IDEs.Delete(r.Context(), urlParam(r, "name"), queryString(r, "environment")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) listSandboxImages(w http.ResponseWriter, _ *http.Request) {
	if h.deps.Sandboxes == nil {
		writeError(w, missingService("Sandbox service"))
		return
	}
	writeSuccess(w, h.deps.Sandboxes.ListRuntimes())
}

func (h *Handler) executeSandbox(w http.ResponseWriter, r *http.Request) {
	var req sandboxExecutionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Stream != nil && *req.Stream {
		h.serveSSENoCloser(w, r, func(ctx context.Context, sink domain.EventStreamSink) error {
			return h.deps.Sandboxes.StreamExecution(ctx, req.toService(), currentPrincipal(r).UserID, sink)
		})
		return
	}
	result, err := h.deps.Sandboxes.Execute(r.Context(), req.toService(), currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, result)
}

func (h *Handler) createSandboxInstance(w http.ResponseWriter, r *http.Request) {
	var req service.SandboxInstanceCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	inst, err := h.deps.Sandboxes.CreateInstance(r.Context(), req, currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, inst)
}

func (h *Handler) listSandboxInstances(w http.ResponseWriter, r *http.Request) {
	list, err := h.deps.Sandboxes.ListInstances(r.Context(), queryString(r, "environment"), queryString(r, "image"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, list)
}

func (h *Handler) getSandboxInstance(w http.ResponseWriter, r *http.Request) {
	inst, err := h.deps.Sandboxes.GetInstance(r.Context(), urlParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, inst)
}

func (h *Handler) deleteSandboxInstance(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Sandboxes.DeleteInstance(r.Context(), urlParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) execSandboxInstance(w http.ResponseWriter, r *http.Request) {
	var req sandboxInstanceExecRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if req.Stream != nil && *req.Stream {
		h.serveSSENoCloser(w, r, func(ctx context.Context, sink domain.EventStreamSink) error {
			return h.deps.Sandboxes.StreamExecInstance(ctx, urlParam(r, "id"), service.SandboxInstanceExecRequest{
				Command:        req.Command,
				TimeoutSeconds: req.TimeoutSeconds,
			}, sink)
		})
		return
	}
	result, err := h.deps.Sandboxes.ExecInstance(r.Context(), urlParam(r, "id"), service.SandboxInstanceExecRequest{
		Command:        req.Command,
		TimeoutSeconds: req.TimeoutSeconds,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, result)
}

func (h *Handler) sandboxFileTarget(w http.ResponseWriter, r *http.Request) (*service.SandboxTerminalTarget, bool) {
	if h.deps.Sandboxes == nil || h.deps.PodFiles == nil {
		writeError(w, missingService("Sandbox service"))
		return nil, false
	}
	target, err := h.deps.Sandboxes.ResolveTerminalTarget(r.Context(), urlParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return nil, false
	}
	return target, true
}

func (h *Handler) listSandboxFiles(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	entries, err := h.deps.PodFiles.ListDirectory(r.Context(), target.Environment, target.Namespace, target.PodName, sandboxContainer, resolvedPath(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, entries)
}

func (h *Handler) downloadSandboxFile(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	h.writeFileDownload(w, r, target.Environment, target.Namespace, target.PodName, sandboxContainer, queryString(r, "path"))
}

func (h *Handler) getSandboxFileContent(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	content, err := h.deps.PodFiles.ReadTextFile(r.Context(), target.Environment, target.Namespace, target.PodName, sandboxContainer, queryString(r, "path"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, fileContentResponse{Path: queryString(r, "path"), Content: content})
}

func (h *Handler) saveSandboxFileContent(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	var req fileSaveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		writeError(w, apperr.New("Path is required"))
		return
	}
	if err := h.deps.PodFiles.WriteTextFile(r.Context(), target.Environment, target.Namespace, target.PodName, sandboxContainer, req.Path, req.Content); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) uploadSandboxFile(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	h.writeFileUpload(w, r, target.Environment, target.Namespace, target.PodName, sandboxContainer)
}

func (h *Handler) deleteSandboxFile(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	if err := h.deps.PodFiles.DeletePath(r.Context(), target.Environment, target.Namespace, target.PodName, sandboxContainer, queryString(r, "path")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) renameSandboxFile(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	var req fileRenameRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.FromPath) == "" || strings.TrimSpace(req.ToPath) == "" {
		writeError(w, apperr.New("fromPath and toPath are required"))
		return
	}
	if err := h.deps.PodFiles.RenamePath(r.Context(), target.Environment, target.Namespace, target.PodName, sandboxContainer, req.FromPath, req.ToPath); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}

func (h *Handler) createSandboxDirectory(w http.ResponseWriter, r *http.Request) {
	target, ok := h.sandboxFileTarget(w, r)
	if !ok {
		return
	}
	var req directoryCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		writeError(w, apperr.New("Path is required"))
		return
	}
	if err := h.deps.PodFiles.CreateDirectory(r.Context(), target.Environment, target.Namespace, target.PodName, sandboxContainer, req.Path); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess[any](w, nil)
}
