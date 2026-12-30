package httpapi

import (
	"bufio"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

const slowRequestThreshold = 2 * time.Second

type requestLogMetaKey struct{}

type requestLogMeta struct {
	userID   string
	username string
}

func recordRequestPrincipal(ctx context.Context, p Principal) {
	if meta, ok := ctx.Value(requestLogMetaKey{}).(*requestLogMeta); ok && meta != nil {
		meta.userID = p.UserID
		meta.username = p.Username
	}
}

type loggingResponseWriter struct {
	http.ResponseWriter
	method   string
	path     string
	meta     *requestLogMeta
	status   int
	written  bool
	hijacked bool
	bizError string
}

func (w *loggingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *loggingResponseWriter) WriteHeader(code int) {
	if !w.written {
		w.status = code
		w.written = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *loggingResponseWriter) Write(b []byte) (int, error) {
	if !w.written {
		w.status = http.StatusOK
		w.written = true
	}
	return w.ResponseWriter.Write(b)
}

func (w *loggingResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *loggingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("http.Hijacker not supported")
	}
	w.hijacked = true
	return hijacker.Hijack()
}

func (w *loggingResponseWriter) operator() string {
	if w.meta == nil {
		return ""
	}
	if w.meta.username != "" {
		return w.meta.username
	}
	return w.meta.userID
}

func requestLoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		meta := &requestLogMeta{}
		ctx := context.WithValue(r.Context(), requestLogMetaKey{}, meta)
		lrw := &loggingResponseWriter{
			ResponseWriter: w,
			method:         r.Method,
			path:           r.URL.Path,
			meta:           meta,
			status:         http.StatusOK,
		}
		startedAt := time.Now()
		next.ServeHTTP(lrw, r.WithContext(ctx))

		duration := time.Since(startedAt)
		durationMs := duration.Milliseconds()
		status := lrw.status
		isStream := lrw.hijacked || strings.HasPrefix(lrw.Header().Get("Content-Type"), "text/event-stream")

		if r.URL.Path == "/api/health" && status < http.StatusBadRequest {
			return
		}
		if (r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/")) && status < http.StatusBadRequest {
			return
		}

		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"durationMs", durationMs,
			"remoteAddr", r.RemoteAddr,
		}
		if op := lrw.operator(); op != "" {
			attrs = append(attrs, "operator", op)
		}
		if lrw.bizError != "" {
			attrs = append(attrs, "reason", lrw.bizError)
		}

		switch {
		case status >= http.StatusInternalServerError:
			slog.Error("HTTP request failed", attrs...)
		case status >= http.StatusBadRequest:
			slog.Warn("HTTP request error", attrs...)
		case lrw.bizError != "":
			slog.Warn("HTTP request rejected", attrs...)
		case isWriteMethod(r.Method):
			slog.Info("HTTP request completed", attrs...)
		case !isStream && duration >= slowRequestThreshold:
			slog.Warn("Slow HTTP request", attrs...)
		default:
			slog.Debug("HTTP request completed", attrs...)
		}
	})
}

func isWriteMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
