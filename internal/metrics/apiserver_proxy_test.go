package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

func TestAPIServerProxyQueriesThroughTheServiceProxy(t *testing.T) {
	var gotPath, gotAuth, gotQuery string
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		gotPath = request.URL.Path
		gotAuth = request.Header.Get("Authorization")
		gotQuery = request.URL.Query().Get("query")
		writer.Write([]byte(`{"status":"success","data":{"result":[]}}`))
	}))
	defer server.Close()

	transport := NewAPIServerProxyPrometheusTransport()
	env := &domain.Environment{
		Name: "prod",
		KubernetesApiServer: &domain.KubernetesApiServer{
			URL:   server.URL,
			Token: "cluster-token",
		},
	}
	backend := config.MetricsBackendConfig{Namespace: "monitoring", ServiceName: "prometheus-operated", Port: 9090}

	body, err := transport.Query(context.Background(), env, backend, `up`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if !strings.Contains(body, `"success"`) {
		t.Fatalf("body = %s", body)
	}
	wantPath := "/api/v1/namespaces/monitoring/services/http:prometheus-operated:9090/proxy/api/v1/query"
	if gotPath != wantPath {
		t.Fatalf("path = %s, want %s", gotPath, wantPath)
	}
	if gotAuth != "Bearer cluster-token" {
		t.Fatalf("auth = %s", gotAuth)
	}
	if gotQuery != "up" {
		t.Fatalf("query = %s", gotQuery)
	}
}

func TestAPIServerProxyMapsMissingServiceToMonitoringNotAvailable(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.NotFound(writer, request)
	}))
	defer server.Close()

	transport := NewAPIServerProxyPrometheusTransport()
	env := &domain.Environment{
		Name:                "prod",
		KubernetesApiServer: &domain.KubernetesApiServer{URL: server.URL, Token: "token"},
	}
	backend := config.MetricsBackendConfig{Namespace: "monitoring", ServiceName: "prometheus-operated", Port: 9090}

	_, err := transport.QueryRange(context.Background(), env, backend, "up", 1, 2, 30)
	if err == nil {
		t.Fatal("expected monitoring not available")
	}
	if !apperr.IsCode(err, apperr.CodeMonitoringNotAvailable) {
		t.Fatalf("error = %v", err)
	}
}
