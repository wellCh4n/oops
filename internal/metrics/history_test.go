package metrics

import (
	"context"
	"strings"
	"testing"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

type historyStubTransport struct {
	queries   []string
	responses []string
}

func (s *historyStubTransport) QueryRange(_ context.Context, _ *domain.Environment, _ config.MetricsBackendConfig, query string, _, _ int64, _ int) (string, error) {
	s.queries = append(s.queries, query)
	return s.responses[len(s.queries)-1], nil
}

func (s *historyStubTransport) Query(context.Context, *domain.Environment, config.MetricsBackendConfig, string) (string, error) {
	panic("the charts only use range queries")
}

const cpuBody = `{"status":"success","data":{"resultType":"matrix","result":[
  {"metric":{"pod":"my-app-0"},"values":[[1700000000,"137.5"],[1700000060,"210.4"]]}
]}}`

const memoryBody = `{"status":"success","data":{"resultType":"matrix","result":[
  {"metric":{"pod":"my-app-0"},"values":[[1700000000,"268435456"],[1700000060,"270000000"]]}
]}}`

func historyFixture() (*config.MetricsHistoryConfig, *historyStubTransport, *PrometheusPodMetricHistoryProvider, *domain.Environment) {
	history := config.Defaults().Oops.Metrics.History
	history.IntervalSeconds = 30
	transport := &historyStubTransport{}
	provider := NewPrometheusPodMetricHistoryProvider(transport, history)
	environment := &domain.Environment{Name: "prod"}
	return &history, transport, provider, environment
}

func TestCPUAndMemoryAreZippedIntoOneSeriesPerPod(t *testing.T) {
	_, transport, provider, environment := historyFixture()
	transport.responses = append(transport.responses, cpuBody, memoryBody)

	series, err := provider.Query(context.Background(), environment, "team-a", "my-app", 1_700_000_000_000, 1_700_000_120_000, 60, domain.MetricAggregationAvg)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(series) != 1 {
		t.Fatalf("series count = %d, want 1", len(series))
	}
	if series[0].PodName != "my-app-0" {
		t.Fatalf("pod = %s", series[0].PodName)
	}
	points := series[0].Points
	if len(points) != 2 {
		t.Fatalf("points = %d", len(points))
	}
	if points[0].Timestamp != 1_700_000_000_000 || points[1].Timestamp != 1_700_000_060_000 {
		t.Fatalf("timestamps = %+v", points)
	}
	if points[0].CPUMillis != 138 || points[1].CPUMillis != 210 {
		t.Fatalf("cpu = %+v", points)
	}
	if points[0].MemoryBytes != 268_435_456 || points[1].MemoryBytes != 270_000_000 {
		t.Fatalf("memory = %+v", points)
	}
}

func TestPodsAreSelectedByStatefulSetNamingSoNeighbouringAppsCannotMatch(t *testing.T) {
	_, transport, provider, environment := historyFixture()
	transport.responses = append(transport.responses, cpuBody, memoryBody)

	if _, err := provider.Query(context.Background(), environment, "team-a", "my-app", 1_700_000_000_000, 1_700_000_120_000, 60, domain.MetricAggregationAvg); err != nil {
		t.Fatalf("query: %v", err)
	}
	cpuQuery := transport.queries[0]
	if !strings.Contains(cpuQuery, `namespace="team-a"`) {
		t.Fatalf("cpu query missing namespace: %s", cpuQuery)
	}
	if !strings.Contains(cpuQuery, `pod=~"my-app-[0-9]+"`) {
		t.Fatalf("cpu query missing pod matcher: %s", cpuQuery)
	}
	if !strings.Contains(cpuQuery, `container!=""`) {
		t.Fatalf("cpu query missing empty container filter: %s", cpuQuery)
	}
	if !strings.Contains(cpuQuery, `container!="POD"`) {
		t.Fatalf("cpu query missing pause container filter: %s", cpuQuery)
	}
}

func TestAvgUsesTheWholeBucketAsTheRateWindowAndMaxKeepsThePeak(t *testing.T) {
	_, _, provider, _ := historyFixture()
	selector := `namespace="team-a"`

	averaged := provider.cpuQuery(selector, 300, domain.MetricAggregationAvg)
	if !strings.Contains(averaged, `rate(container_cpu_usage_seconds_total{`+selector+`}[300s])`) {
		t.Fatalf("avg cpu query: %s", averaged)
	}
	if !strings.HasSuffix(averaged, "* 1000") {
		t.Fatalf("avg cpu query should convert to millicores: %s", averaged)
	}

	peaked := provider.cpuQuery(selector, 300, domain.MetricAggregationMax)
	if !strings.HasPrefix(peaked, "max_over_time(") {
		t.Fatalf("max cpu query: %s", peaked)
	}
	if !strings.Contains(peaked, "[60s]") {
		t.Fatalf("max cpu query missing short rate window: %s", peaked)
	}
	if !strings.Contains(peaked, "[300s:30s]") {
		t.Fatalf("max cpu query missing bucket subquery: %s", peaked)
	}

	memoryAveraged := provider.memoryQuery(selector, 300, domain.MetricAggregationAvg)
	if !strings.HasPrefix(memoryAveraged, "avg_over_time(") {
		t.Fatalf("avg memory query: %s", memoryAveraged)
	}
	if !strings.HasPrefix(provider.memoryQuery(selector, 300, domain.MetricAggregationMax), "max_over_time(") {
		t.Fatalf("max memory query: %s", provider.memoryQuery(selector, 300, domain.MetricAggregationMax))
	}
}

func TestAPodMissingFromEitherMetricIsDroppedRatherThanChartedAsZero(t *testing.T) {
	_, transport, provider, environment := historyFixture()
	transport.responses = append(transport.responses, `{"status":"success","data":{"result":[
                  {"metric":{"pod":"my-app-0"},"values":[[1700000000,"1"]]},
                  {"metric":{"pod":"my-app-1"},"values":[[1700000000,"1"]]}
                ]}}`, `{"status":"success","data":{"result":[
                  {"metric":{"pod":"my-app-0"},"values":[[1700000000,"1024"]]}
                ]}}`)

	series, err := provider.Query(context.Background(), environment, "team-a", "my-app", 1_700_000_000_000, 1_700_000_120_000, 60, domain.MetricAggregationAvg)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(series) != 1 || series[0].PodName != "my-app-0" {
		t.Fatalf("series = %+v", series)
	}
}

func TestAnErrorFromTheBackendSurfacesInsteadOfLookingLikeAnEmptyChart(t *testing.T) {
	_, transport, provider, environment := historyFixture()
	transport.responses = append(transport.responses, `{"status":"error","errorType":"bad_data","error":"invalid parameter \"step\""}`)

	_, err := provider.Query(context.Background(), environment, "team-a", "my-app", 1_700_000_000_000, 1_700_000_120_000, 60, domain.MetricAggregationAvg)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "invalid parameter") {
		t.Fatalf("error = %v", err)
	}
}

func TestNamesThatCouldBreakOutOfALabelMatcherAreRejected(t *testing.T) {
	_, _, provider, environment := historyFixture()
	_, err := provider.Query(context.Background(), environment, `team-a",namespace=~".*`, "my-app", 0, 1000, 60, domain.MetricAggregationAvg)
	if err == nil {
		t.Fatal("expected invalid namespace to be rejected")
	}
	_, err = provider.Query(context.Background(), environment, "team-a", `my-app"}`, 0, 1000, 60, domain.MetricAggregationAvg)
	if err == nil {
		t.Fatal("expected invalid application name to be rejected")
	}
}

func TestTheBackendAddressDefaultsToWhereKubePrometheusStackInstallsItself(t *testing.T) {
	backend := config.Defaults().Oops.Metrics.History.Backend
	if got := backendDescribe(backend); got != "monitoring/prometheus-operated:9090" {
		t.Fatalf("describe = %s", got)
	}
}

func TestBlankingTheNamespaceTurnsTheChartsOffInsteadOfFailingPerRequest(t *testing.T) {
	history, _, _, environment := historyFixture()
	history.Backend.Namespace = ""
	provider := NewPrometheusPodMetricHistoryProvider(&historyStubTransport{}, *history)

	_, err := provider.Query(context.Background(), environment, "team-a", "my-app", 1_700_000_000_000, 1_700_000_120_000, 60, domain.MetricAggregationAvg)
	if err == nil {
		t.Fatal("expected monitoring not available")
	}
	if !bizerr.IsCode(err, bizerr.CodeMonitoringNotAvailable) {
		t.Fatalf("error = %v", err)
	}
	if provider.IsEnabled() {
		t.Fatal("provider should be disabled when namespace is blank")
	}
}

func TestGapsInASeriesAreSkippedRatherThanReadAsZero(t *testing.T) {
	parsed, err := parseMatrix(`{"status":"success","data":{"result":[
                  {"metric":{"pod":"my-app-0"},"values":[[1700000000,"1"],[1700000060,"NaN"],[1700000120,"3"]]}
                ]}}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed["my-app-0"]) != 2 {
		t.Fatalf("points = %d, want 2", len(parsed["my-app-0"]))
	}
}
