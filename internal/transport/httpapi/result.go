package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/wellch4n/oops/internal/apperr"
)

// Result is the REST envelope used by every JSON endpoint.
// On success, Message MUST serialize as JSON null.
type Result[T any] struct {
	Success bool    `json:"success"`
	Message *string `json:"message"`
	Data    T       `json:"data"`
}

func successResult[T any](data T) Result[T] {
	return Result[T]{Success: true, Message: nil, Data: data}
}

func failureResult(message string) Result[any] {
	return Result[any]{Success: false, Message: &message, Data: nil}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Debug("failed to write JSON response", "error", err)
	}
}

func writeSuccess[T any](w http.ResponseWriter, data T) {
	writeJSON(w, http.StatusOK, successResult(data))
}

func writeFailure(w http.ResponseWriter, message string) {
	if lrw, ok := w.(*loggingResponseWriter); ok {
		lrw.bizError = message
	}
	writeJSON(w, http.StatusOK, failureResult(message))
}

func writeFailureStatus(w http.ResponseWriter, status int, message string) {
	if lrw, ok := w.(*loggingResponseWriter); ok {
		lrw.bizError = message
	}
	writeJSON(w, status, failureResult(message))
}

func writeError(w http.ResponseWriter, err error) {
	if err == nil {
		writeFailure(w, "Internal server error")
		return
	}
	if biz, ok := apperr.As(err); ok {
		status := biz.HTTPStatus
		if status == 0 {
			status = http.StatusOK
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusMethodNotAllowed {
			http.Error(w, biz.Error(), status)
			return
		}
		writeFailure(w, biz.Error())
		return
	}
	if msg, ok := formatKubernetesAPIError(err); ok {
		attrs := []any{"message", msg, "error", err}
		if lrw, ok := w.(*loggingResponseWriter); ok {
			attrs = append(attrs, "method", lrw.method, "path", lrw.path, "operator", lrw.operator())
		}
		slog.Warn("Kubernetes API error", attrs...)
		writeFailure(w, msg)
		return
	}
	attrs := []any{"error", err}
	if lrw, ok := w.(*loggingResponseWriter); ok {
		attrs = append(attrs, "method", lrw.method, "path", lrw.path, "operator", lrw.operator())
	}
	slog.Error("Unhandled exception", attrs...)
	writeFailure(w, "Internal server error")
}

func formatKubernetesAPIError(err error) (string, bool) {
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return "", false
	}
	code := int(status.Status().Code)
	detail := strings.TrimSpace(status.Status().Message)
	switch {
	case code == http.StatusUnauthorized:
		return "Kubernetes API authentication failed (HTTP 401). Please verify the environment's API token.", true
	case code == http.StatusForbidden:
		if detail != "" {
			return fmt.Sprintf("Kubernetes API access forbidden (HTTP 403): %s", detail), true
		}
		return "Kubernetes API access forbidden (HTTP 403). Please verify the service account RBAC permissions.", true
	case code == http.StatusTooManyRequests || code >= http.StatusInternalServerError:
		if detail != "" {
			return fmt.Sprintf("Kubernetes API server error (HTTP %d): %s", code, detail), true
		}
		return fmt.Sprintf("Kubernetes API server returned HTTP %d. Please retry later.", code), true
	case detail != "":
		return detail, true
	default:
		return "", false
	}
}

func decodeJSON(r *http.Request, dest any) error {
	if r.Body == nil {
		return apperr.New("Request body is required")
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dest); err != nil {
		return apperr.New("Invalid request body")
	}
	return nil
}
