package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Error represents a domain or business-rule failure that maps cleanly to the
// REST Result envelope (HTTP 200 with success=false by default, matching OOPS's
// API contract, unless an explicit HTTP status like 401/403/405 is set).
type Error struct {
	Code       string
	Message    string
	HTTPStatus int
	Cause      error
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "business error"
}

func (e *Error) Unwrap() error {
	return e.Cause
}

// New creates a standard business error (returned as HTTP 200 with success=false).
func New(message string) *Error {
	return &Error{Message: message, HTTPStatus: http.StatusOK}
}

// Newf creates a formatted business error.
func Newf(format string, args ...any) *Error {
	return &Error{Message: fmt.Sprintf(format, args...), HTTPStatus: http.StatusOK}
}

// Wrap wraps a cause in a standard business error.
func Wrap(message string, cause error) *Error {
	return &Error{Message: message, HTTPStatus: http.StatusOK, Cause: cause}
}

// Forbidden creates an HTTP 403 authorization error.
func Forbidden(message string) *Error {
	return &Error{Code: "FORBIDDEN", Message: message, HTTPStatus: http.StatusForbidden}
}

// Unauthorized creates an HTTP 401 authentication error.
func Unauthorized(message string) *Error {
	return &Error{Code: "UNAUTHORIZED", Message: message, HTTPStatus: http.StatusUnauthorized}
}

// EnvironmentUnreachable signals that a Kubernetes cluster could not be reached.
func EnvironmentUnreachable(message string, cause error) *Error {
	return &Error{Code: "ENVIRONMENT_UNREACHABLE", Message: message, HTTPStatus: http.StatusOK, Cause: cause}
}

// MonitoringNotAvailable signals that no Prometheus-compatible metrics backend is reachable.
const CodeMonitoringNotAvailable = "MONITORING_NOT_AVAILABLE"

// MonitoringNotAvailable returns the sentinel error code rendered by the UI as a setup prompt.
func MonitoringNotAvailable() *Error {
	return &Error{Code: CodeMonitoringNotAvailable, Message: CodeMonitoringNotAvailable, HTTPStatus: http.StatusOK}
}

// IsCode checks whether err or any wrapped error is a *apperr.Error with the given code.
func IsCode(err error, code string) bool {
	var bizErr *Error
	return errors.As(err, &bizErr) && bizErr.Code == code
}

// IsEnvironmentUnreachable reports whether err indicates an unreachable cluster.
func IsEnvironmentUnreachable(err error) bool {
	return IsCode(err, "ENVIRONMENT_UNREACHABLE")
}

// As extracts *apperr.Error from err.
func As(err error) (*Error, bool) {
	var bizErr *Error
	if errors.As(err, &bizErr) {
		return bizErr, true
	}
	return nil, false
}
