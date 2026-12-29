package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPServerInitializeAndCustomPrompt(t *testing.T) {
	handler := NewHandler(Deps{
		AgentPrompt: "Use domestic package mirrors inside Dockerfile RUN steps.",
		UserIDFromContext: func(ctx context.Context) (string, bool) {
			return "user-1", true
		},
	})

	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Host = "oops.example.com"
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "oops-mcp-server")
	assert.Contains(t, rec.Body.String(), "Use domestic package mirrors")
}

func TestTailLogCaptureIsBounded(t *testing.T) {
	cap := newTailLogCapture(10)
	_, err := cap.Write([]byte("123456"))
	require.NoError(t, err)
	assert.False(t, cap.Truncated())
	assert.Equal(t, int64(6), cap.TotalBytes())
	assert.Equal(t, "123456", string(cap.Bytes()))

	_, err = cap.Write([]byte("7890abcd"))
	require.NoError(t, err)
	assert.True(t, cap.Truncated())
	assert.Equal(t, int64(14), cap.TotalBytes())
	assert.Equal(t, "567890abcd", string(cap.Bytes()))

	_, err = cap.Write([]byte("0123456789XYZ"))
	require.NoError(t, err)
	assert.True(t, cap.Truncated())
	assert.Equal(t, int64(27), cap.TotalBytes())
	assert.Equal(t, "3456789XYZ", string(cap.Bytes()))
}

func TestMCPToolNamesMatchJava(t *testing.T) {
	handler := NewHandler(Deps{
		UserIDFromContext: func(ctx context.Context) (string, bool) { return "u1", true },
	})
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	out := rec.Body.String()
	assert.Contains(t, out, "update_application_config_items")
	assert.Contains(t, out, "prepare_zip_upload")
	assert.NotContains(t, out, "set_application_config_items")
	assert.NotContains(t, out, "prepare_zip_source_upload")
}
