package metrics

import (
	"context"
	"strconv"
	"strings"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

// PrometheusQueryTransport issues one call against an environment's monitoring
// backend and hands back the raw JSON body. Split out from its callers so query
// construction and response mapping can be tested without a cluster.
type PrometheusQueryTransport interface {
	QueryRange(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, query string, startSeconds, endSeconds int64, stepSeconds int) (string, error)
	Query(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, query string) (string, error)
}

func backendConfigured(backend config.MetricsBackendConfig) bool {
	return strings.TrimSpace(backend.Namespace) != "" &&
		strings.TrimSpace(backend.ServiceName) != "" &&
		backend.Port > 0
}

func backendDescribe(backend config.MetricsBackendConfig) string {
	return backend.Namespace + "/" + backend.ServiceName + ":" + strconv.Itoa(backend.Port)
}
