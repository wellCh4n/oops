package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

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
	writeJSON(w, http.StatusOK, failureResult(message))
}

func writeFailureStatus(w http.ResponseWriter, status int, message string) {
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
	slog.Error("Unhandled exception", "error", err)
	writeFailure(w, "Internal server error")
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
