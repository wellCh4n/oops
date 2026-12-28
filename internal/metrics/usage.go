package metrics

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

const maxPeakSubquerySteps = 240

type podKey struct {
	Namespace string
	PodName   string
}

// PrometheusEnvironmentResourceUsageProvider fetches cluster-wide per-replica
// CPU and memory aggregates using four parallel instant PromQL queries.
type PrometheusEnvironmentResourceUsageProvider struct {
	transport PrometheusQueryTransport
	history   config.MetricsHistoryConfig
}

// NewPrometheusEnvironmentResourceUsageProvider constructs a usage provider.
func NewPrometheusEnvironmentResourceUsageProvider(transport PrometheusQueryTransport, history config.MetricsHistoryConfig) *PrometheusEnvironmentResourceUsageProvider {
	return &PrometheusEnvironmentResourceUsageProvider{transport: transport, history: history}
}

func (p *PrometheusEnvironmentResourceUsageProvider) IsEnabled() bool {
	return backendConfigured(p.history.Backend)
}

func (p *PrometheusEnvironmentResourceUsageProvider) Query(ctx context.Context, env *domain.Environment, window time.Duration) (map[port.ApplicationKey][]port.ReplicaUsageStats, error) {
	backend := p.history.Backend
	if !backendConfigured(backend) {
		return nil, bizerr.MonitoringNotAvailable()
	}

	interval := p.intervalSeconds()
	windowSeconds := window.Milliseconds() / 1000
	minWindow := int64(2 * interval)
	if windowSeconds < minWindow {
		windowSeconds = minWindow
	}
	peakStep := p.peakStepSeconds(windowSeconds)

	type vectorResult struct {
		values map[podKey]float64
		err    error
	}

	var wait sync.WaitGroup
	cpuAvgCh := make(chan vectorResult, 1)
	cpuPeakCh := make(chan vectorResult, 1)
	memoryAvgCh := make(chan vectorResult, 1)
	memoryPeakCh := make(chan vectorResult, 1)

	run := func(query string, out chan vectorResult) {
		defer wait.Done()
		values, err := p.fetchVector(ctx, env, backend, query)
		out <- vectorResult{values: values, err: err}
	}

	wait.Add(4)
	go run(p.cpuAvgQuery(windowSeconds), cpuAvgCh)
	go run(p.cpuPeakQuery(windowSeconds, peakStep), cpuPeakCh)
	go run(p.memoryAvgQuery(windowSeconds), memoryAvgCh)
	go run(p.memoryPeakQuery(windowSeconds), memoryPeakCh)
	wait.Wait()

	cpuAvg := <-cpuAvgCh
	cpuPeak := <-cpuPeakCh
	memoryAvg := <-memoryAvgCh
	memoryPeak := <-memoryPeakCh
	for _, result := range []vectorResult{cpuAvg, cpuPeak, memoryAvg, memoryPeak} {
		if result.err != nil {
			return nil, result.err
		}
	}
	return mergeByApplication(cpuAvg.values, cpuPeak.values, memoryAvg.values, memoryPeak.values), nil
}

// peakStepSeconds scales the CPU peak subquery step with the window so the
// backend evaluates at most 240 points even on a 7-day window, and at least two
// scrape intervals so rate always has two samples to subtract.
func (p *PrometheusEnvironmentResourceUsageProvider) peakStepSeconds(windowSeconds int64) int64 {
	interval := int64(p.intervalSeconds())
	ideal := windowSeconds / maxPeakSubquerySteps
	intervalsPerStep := (ideal + interval - 1) / interval
	if intervalsPerStep < 2 {
		intervalsPerStep = 2
	}
	return intervalsPerStep * interval
}

func (p *PrometheusEnvironmentResourceUsageProvider) cpuAvgQuery(windowSeconds int64) string {
	return fmt.Sprintf(`sum by (namespace, pod) (rate(container_cpu_usage_seconds_total{%s}[%ds])) * 1000`, containerFilter, windowSeconds)
}

func (p *PrometheusEnvironmentResourceUsageProvider) cpuPeakQuery(windowSeconds, stepSeconds int64) string {
	perPod := fmt.Sprintf(`sum by (namespace, pod) (rate(container_cpu_usage_seconds_total{%s}[%ds]))`, containerFilter, stepSeconds)
	return fmt.Sprintf("max_over_time((%s)[%ds:%ds]) * 1000", perPod, windowSeconds, stepSeconds)
}

func (p *PrometheusEnvironmentResourceUsageProvider) memoryAvgQuery(windowSeconds int64) string {
	return fmt.Sprintf(`sum by (namespace, pod) (avg_over_time(container_memory_working_set_bytes{%s}[%ds]))`, containerFilter, windowSeconds)
}

func (p *PrometheusEnvironmentResourceUsageProvider) memoryPeakQuery(windowSeconds int64) string {
	return fmt.Sprintf(`sum by (namespace, pod) (max_over_time(container_memory_working_set_bytes{%s}[%ds]))`, containerFilter, windowSeconds)
}

func (p *PrometheusEnvironmentResourceUsageProvider) fetchVector(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, query string) (map[podKey]float64, error) {
	body, err := p.transport.Query(ctx, env, backend, query)
	if err != nil {
		return nil, err
	}
	return parseVector(body)
}

func (p *PrometheusEnvironmentResourceUsageProvider) intervalSeconds() int {
	if p.history.IntervalSeconds > 0 {
		return p.history.IntervalSeconds
	}
	return 30
}

func parseVector(body string) (map[podKey]float64, error) {
	root, err := parsePrometheusBody(body)
	if err != nil {
		return nil, err
	}
	byPod := make(map[podKey]float64)
	for _, series := range root.Data.Result {
		namespace := metricLabel(series.Metric, "namespace")
		podName := metricLabel(series.Metric, "pod")
		if namespace == "" || podName == "" {
			continue
		}
		if len(series.Value) < 2 {
			continue
		}
		reading, ok := jsonFloat(series.Value[1])
		if !ok || math.IsNaN(reading) || math.IsInf(reading, 0) || reading < 0 {
			continue
		}
		byPod[podKey{Namespace: namespace, PodName: podName}] = reading
	}
	return byPod, nil
}

func mergeByApplication(cpuAvg, cpuPeak, memoryAvg, memoryPeak map[podKey]float64) map[port.ApplicationKey][]port.ReplicaUsageStats {
	keys := make([]podKey, 0)
	seen := make(map[podKey]struct{})
	appendKeys := func(values map[podKey]float64) {
		for key := range values {
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	appendKeys(cpuAvg)
	appendKeys(cpuPeak)
	appendKeys(memoryAvg)
	appendKeys(memoryPeak)

	grouped := make(map[port.ApplicationKey][]port.ReplicaUsageStats)
	for _, key := range keys {
		pod := parseStatefulSetPod(key.PodName)
		if pod == nil {
			continue
		}
		appKey := port.ApplicationKey{Namespace: key.Namespace, ApplicationName: pod.ApplicationName}
		grouped[appKey] = append(grouped[appKey], port.ReplicaUsageStats{
			Ordinal:       pod.Ordinal,
			CPUAvgMillis:  roundedLong(cpuAvg, key),
			CPUPeakMillis: roundedLong(cpuPeak, key),
			MemAvgBytes:   roundedLong(memoryAvg, key),
			MemPeakBytes:  roundedLong(memoryPeak, key),
		})
	}
	return grouped
}

func roundedLong(values map[podKey]float64, key podKey) *int64 {
	value, ok := values[key]
	if !ok {
		return nil
	}
	rounded := int64(math.Round(value))
	return &rounded
}
