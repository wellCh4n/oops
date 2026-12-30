package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestLoggingMiddlewareWriteAndError(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recordRequestPrincipal(r.Context(), Principal{UserID: "u1", Username: "alice"})
		switch r.URL.Path {
		case "/api/health":
			writeSuccess(w, "ok")
		case "/api/items":
			_, ok := w.(http.Flusher)
			require.True(t, ok, "loggingResponseWriter must preserve http.Flusher")
			writeSuccess(w, "created")
		case "/api/rejected":
			writeFailure(w, "Application is being deployed")
		default:
			http.Error(w, "boom", http.StatusInternalServerError)
		}
	}))

	// Health check should not log at info level.
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.Empty(t, buf.String())

	// Write request should log at INFO with operator.
	req = httptest.NewRequest(http.MethodPost, "/api/items", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.Contains(t, buf.String(), `msg="HTTP request completed"`)
	assert.Contains(t, buf.String(), `method=POST`)
	assert.Contains(t, buf.String(), `path=/api/items`)
	assert.Contains(t, buf.String(), `operator=alice`)

	buf.Reset()
	// Business failure (HTTP 200 with success=false) should log at WARN with reason.
	req = httptest.NewRequest(http.MethodPost, "/api/rejected", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.Contains(t, buf.String(), `level=WARN`)
	assert.Contains(t, buf.String(), `msg="HTTP request rejected"`)
	assert.Contains(t, buf.String(), `reason="Application is being deployed"`)

	buf.Reset()
	// 500 error should log at ERROR.
	req = httptest.NewRequest(http.MethodGet, "/api/crash", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	assert.Contains(t, buf.String(), `level=ERROR`)
	assert.Contains(t, buf.String(), `msg="HTTP request failed"`)
	assert.Contains(t, buf.String(), `status=500`)
}
