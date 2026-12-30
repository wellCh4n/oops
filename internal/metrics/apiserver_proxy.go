package metrics

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

const prometheusProxyTimeout = 30 * time.Second

// APIServerProxyPrometheusTransport reaches the monitoring backend through the
// Kubernetes API server's service proxy. Prometheus and VictoriaMetrics are
// normally ClusterIP Services, unreachable from outside the cluster. Proxying
// through the API server means OOPS needs no extra network path and no second
// credential — the environment's existing token authorises the call.
type APIServerProxyPrometheusTransport struct {
	httpClient *http.Client
}

// NewAPIServerProxyPrometheusTransport builds a transport that talks to the
// cluster API server with insecure TLS (matching typical self-signed clusters)
// and the environment Bearer token.
func NewAPIServerProxyPrometheusTransport() *APIServerProxyPrometheusTransport {
	return &APIServerProxyPrometheusTransport{
		httpClient: &http.Client{
			Timeout: prometheusProxyTimeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // cluster API servers commonly use private CAs
			},
		},
	}
}

func (t *APIServerProxyPrometheusTransport) QueryRange(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, query string, startSeconds, endSeconds int64, stepSeconds int) (string, error) {
	path := "query_range?query=" + url.QueryEscape(query) +
		"&start=" + fmt.Sprintf("%d", startSeconds) +
		"&end=" + fmt.Sprintf("%d", endSeconds) +
		"&step=" + fmt.Sprintf("%d", stepSeconds)
	return t.get(ctx, env, backend, path)
}

func (t *APIServerProxyPrometheusTransport) Query(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, query string) (string, error) {
	return t.get(ctx, env, backend, "query?query="+url.QueryEscape(query))
}

func (t *APIServerProxyPrometheusTransport) get(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, apiPath string) (string, error) {
	if env == nil || env.KubernetesApiServer == nil || strings.TrimSpace(env.KubernetesApiServer.URL) == "" {
		return "", apperr.MonitoringNotAvailable()
	}

	masterURL := strings.TrimRight(env.KubernetesApiServer.URL, "/")
	requestURL := masterURL +
		"/api/v1/namespaces/" + backend.Namespace +
		"/services/http:" + backend.ServiceName + ":" + fmt.Sprintf("%d", backend.Port) +
		"/proxy/api/v1/" + apiPath

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return "", t.reachFailure(env, backend, err)
	}
	if token := strings.TrimSpace(env.KubernetesApiServer.Token); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := t.httpClient
	if client == nil {
		client = NewAPIServerProxyPrometheusTransport().httpClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", t.reachFailure(env, backend, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", t.reachFailure(env, backend, err)
	}

	if resp.StatusCode == http.StatusNotFound {
		slog.Warn("No monitoring backend found", "env", env.Name, "backend", backendDescribe(backend))
		return "", apperr.MonitoringNotAvailable()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", t.reachFailure(env, backend, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	if len(body) == 0 {
		slog.Warn("No monitoring backend found", "env", env.Name, "backend", backendDescribe(backend))
		return "", apperr.MonitoringNotAvailable()
	}
	return string(body), nil
}

func (t *APIServerProxyPrometheusTransport) reachFailure(env *domain.Environment, backend config.MetricsBackendConfig, cause error) error {
	name := ""
	if env != nil {
		name = env.Name
	}
	slog.Warn("Monitoring query failed", "env", name, "backend", backendDescribe(backend), "error", cause)
	return apperr.Wrap("Cannot reach the monitoring backend at "+backendDescribe(backend)+": "+cause.Error(), cause)
}
