package httpapi

import (
	"net/http"

	"github.com/wellch4n/oops/internal/transport/ws"
)

const sandboxContainer = "sandbox"

func (h *Handler) applicationTerminal(w http.ResponseWriter, r *http.Request) {
	if h.deps.Environments == nil || h.deps.Terminals == nil {
		http.Error(w, "terminal unavailable", http.StatusServiceUnavailable)
		return
	}
	namespace := urlParam(r, "namespace")
	podName := urlParam(r, "pod")
	container := urlParam(r, "name")
	environmentName := queryString(r, "environment")
	env, err := h.deps.Environments.GetEnvironment(r.Context(), environmentName)
	if err != nil {
		ws.RejectTerminal(w, r, err.Error())
		return
	}
	if env == nil {
		ws.RejectTerminal(w, r, "Environment not found")
		return
	}
	ws.ServeTerminal(w, r, h.deps.Terminals, env, namespace, podName, container, currentPrincipal(r).UserID)
}

func (h *Handler) sandboxTerminal(w http.ResponseWriter, r *http.Request) {
	if h.deps.Sandboxes == nil || h.deps.Terminals == nil {
		http.Error(w, "terminal unavailable", http.StatusServiceUnavailable)
		return
	}
	sandboxID := urlParam(r, "sandboxId")
	target, err := h.deps.Sandboxes.ResolveTerminalTarget(r.Context(), sandboxID)
	if err != nil {
		ws.RejectTerminal(w, r, err.Error())
		return
	}
	if target == nil {
		ws.RejectTerminal(w, r, "Sandbox not found")
		return
	}
	ws.ServeTerminal(w, r, h.deps.Terminals, target.Environment, target.Namespace, target.PodName, sandboxContainer, currentPrincipal(r).UserID)
}
