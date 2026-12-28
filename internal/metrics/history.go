package metrics

import (
	"context"
	"fmt"
	"math"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

// PrometheusPodMetricHistoryProvider reads the usage curves from an environment's
// Prometheus-compatible backend.
type PrometheusPodMetricHistoryProvider struct {
	transport PrometheusQueryTransport
	history   config.MetricsHistoryConfig
}

// NewPrometheusPodMetricHistoryProvider constructs a history provider.
func NewPrometheusPodMetricHistoryProvider(transport PrometheusQueryTransport, history config.MetricsHistoryConfig) *PrometheusPodMetricHistoryProvider {
	return &PrometheusPodMetricHistoryProvider{transport: transport, history: history}
}

func (p *PrometheusPodMetricHistoryProvider) IsEnabled() bool {
	return backendConfigured(p.history.Backend)
}

func (p *PrometheusPodMetricHistoryProvider) Query(ctx context.Context, env *domain.Environment, namespace, appName string, startMillis, endMillis int64, stepSeconds int, agg domain.MetricAggregation) ([]port.PodMetricSeries, error) {
	backend := p.history.Backend
	if !backendConfigured(backend) {
		return nil, bizerr.MonitoringNotAvailable()
	}
	startSeconds := startMillis / 1000
	endSeconds := endMillis / 1000
	selector, err := podSelector(namespace, appName)
	if err != nil {
		return nil, err
	}

	cpu, err := p.fetch(ctx, env, backend, p.cpuQuery(selector, stepSeconds, agg), startSeconds, endSeconds, stepSeconds)
	if err != nil {
		return nil, err
	}
	memory, err := p.fetch(ctx, env, backend, p.memoryQuery(selector, stepSeconds, agg), startSeconds, endSeconds, stepSeconds)
	if err != nil {
		return nil, err
	}
	return mergeSeries(cpu, memory), nil
}

// cpuQuery: CPU is a counter, so it always goes through rate. For AVG the rate
// window is the whole bucket; for MAX short rate windows are evaluated inside
// the bucket and the highest one kept.
func (p *PrometheusPodMetricHistoryProvider) cpuQuery(selector string, stepSeconds int, aggregation domain.MetricAggregation) string {
	rateWindow := p.rateWindowSeconds()
	perPodRate := `sum by (pod) (rate(container_cpu_usage_seconds_total{%s}[%ds]))`
	if aggregation == domain.MetricAggregationMax {
		inner := fmt.Sprintf(perPodRate, selector, rateWindow)
		return fmt.Sprintf("max_over_time((%s)[%ds:%ds]) * 1000", inner, stepSeconds, p.intervalSeconds())
	}
	return fmt.Sprintf(perPodRate, selector, stepSeconds) + " * 1000"
}

// memoryQuery: memory is a gauge, so the bucket is reduced with a subquery.
func (p *PrometheusPodMetricHistoryProvider) memoryQuery(selector string, stepSeconds int, aggregation domain.MetricAggregation) string {
	perPod := fmt.Sprintf(`sum by (pod) (container_memory_working_set_bytes{%s})`, selector)
	reducer := "avg_over_time"
	if aggregation == domain.MetricAggregationMax {
		reducer = "max_over_time"
	}
	return fmt.Sprintf("%s((%s)[%ds:%ds])", reducer, perPod, stepSeconds, p.intervalSeconds())
}

func (p *PrometheusPodMetricHistoryProvider) rateWindowSeconds() int {
	window := 2 * p.intervalSeconds()
	if window < 2 {
		return 2
	}
	return window
}

func (p *PrometheusPodMetricHistoryProvider) intervalSeconds() int {
	if p.history.IntervalSeconds > 0 {
		return p.history.IntervalSeconds
	}
	return 30
}

func (p *PrometheusPodMetricHistoryProvider) fetch(ctx context.Context, env *domain.Environment, backend config.MetricsBackendConfig, query string, startSeconds, endSeconds int64, stepSeconds int) (map[string][][2]float64, error) {
	body, err := p.transport.QueryRange(ctx, env, backend, query, startSeconds, endSeconds, stepSeconds)
	if err != nil {
		return nil, err
	}
	return parseMatrix(body)
}

// parseMatrix reads a query_range matrix into pod -> [[epochSeconds, value], …].
func parseMatrix(body string) (map[string][][2]float64, error) {
	root, err := parsePrometheusBody(body)
	if err != nil {
		return nil, err
	}
	byPod := make(map[string][][2]float64)
	for _, series := range root.Data.Result {
		podName := metricLabel(series.Metric, "pod")
		if podName == "" {
			continue
		}
		points := make([][2]float64, 0, len(series.Values))
		for _, value := range series.Values {
			if len(value) < 2 {
				continue
			}
			timestamp, ok := jsonFloat(value[0])
			if !ok {
				continue
			}
			reading, ok := jsonFloat(value[1])
			if !ok || math.IsNaN(reading) {
				continue
			}
			points = append(points, [2]float64{timestamp, reading})
		}
		if len(points) == 0 {
			continue
		}
		byPod[podName] = points
	}
	return byPod, nil
}

// mergeSeries zips the two independently-queried metrics back together. A point
// missing from either side is dropped rather than shown as zero.
func mergeSeries(cpu, memory map[string][][2]float64) []port.PodMetricSeries {
	series := make([]port.PodMetricSeries, 0, len(cpu))
	for podName, cpuPoints := range cpu {
		memoryPoints, ok := memory[podName]
		if !ok {
			continue
		}
		memoryByTimestamp := make(map[int64]int64, len(memoryPoints))
		for _, point := range memoryPoints {
			memoryByTimestamp[int64(point[0])] = int64(point[1])
		}
		points := make([]port.PodMetricPoint, 0, len(cpuPoints))
		for _, point := range cpuPoints {
			memoryBytes, found := memoryByTimestamp[int64(point[0])]
			if !found {
				continue
			}
			points = append(points, port.PodMetricPoint{
				Timestamp:   int64(point[0]) * 1000,
				CPUMillis:   int64(math.Round(point[1])),
				MemoryBytes: memoryBytes,
			})
		}
		if len(points) > 0 {
			series = append(series, port.PodMetricSeries{PodName: podName, Points: points})
		}
	}
	return series
}
