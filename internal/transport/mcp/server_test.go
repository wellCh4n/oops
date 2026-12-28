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
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "oops-mcp-server")
	assert.Contains(t, rec.Body.String(), "Use domestic package mirrors")
}
