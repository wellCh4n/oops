package metrics

import (
	"context"
	"fmt"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

// PrometheusResourceAlertProbe evaluates the alert condition as a single instant
// query. min_over_time over the window means the lowest reading in that window
// was still above the threshold — "it never dropped below".
type PrometheusResourceAlertProbe struct {
	transport PrometheusQueryTransport
	history   config.MetricsHistoryConfig
}

// NewPrometheusResourceAlertProbe constructs an alert probe.
func NewPrometheusResourceAlertProbe(transport PrometheusQueryTransport, history config.MetricsHistoryConfig) *PrometheusResourceAlertProbe {
	return &PrometheusResourceAlertProbe{transport: transport, history: history}
}

func (p *PrometheusResourceAlertProbe) PodsSustainedAbove(ctx context.Context, env *domain.Environment, namespace, appName string, metric domain.ResourceMetric, threshold int64, window time.Duration) ([]string, error) {
	backend := p.history.Backend
	if !backendConfigured(backend) {
		return nil, apperr.MonitoringNotAvailable()
	}
	selector, err := podSelector(namespace, appName)
	if err != nil {
		return nil, err
	}
	query := p.buildQuery(selector, metric, threshold, window)
	body, err := p.transport.Query(ctx, env, backend, query)
	if err != nil {
		return nil, err
	}
	return parseVectorPods(body)
}

func (p *PrometheusResourceAlertProbe) buildQuery(selector string, metric domain.ResourceMetric, threshold int64, window time.Duration) string {
	interval := p.intervalSeconds()
	windowSeconds := window.Milliseconds() / 1000
	minWindow := int64(interval * 2)
	if windowSeconds < minWindow {
		windowSeconds = minWindow
	}

	var perPod string
	if metric == domain.ResourceMetricCPU {
		perPod = fmt.Sprintf(`sum by (pod) (rate(container_cpu_usage_seconds_total{%s}[%ds])) * 1000`, selector, interval*2)
	} else {
		perPod = fmt.Sprintf(`sum by (pod) (container_memory_working_set_bytes{%s})`, selector)
	}
	return fmt.Sprintf("min_over_time((%s)[%ds:%ds]) > %d", perPod, windowSeconds, interval, threshold)
}

func (p *PrometheusResourceAlertProbe) intervalSeconds() int {
	if p.history.IntervalSeconds > 0 {
		return p.history.IntervalSeconds
	}
	return 30
}

func parseVectorPods(body string) ([]string, error) {
	root, err := parsePrometheusBody(body)
	if err != nil {
		return nil, err
	}
	pods := make([]string, 0)
	seen := make(map[string]struct{})
	for _, series := range root.Data.Result {
		podName := metricLabel(series.Metric, "pod")
		if podName == "" {
			continue
		}
		if _, exists := seen[podName]; exists {
			continue
		}
		seen[podName] = struct{}{}
		pods = append(pods, podName)
	}
	return pods, nil
}
