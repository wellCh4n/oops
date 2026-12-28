package metrics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

type alertStubTransport struct {
	response string
}

func (s *alertStubTransport) QueryRange(context.Context, *domain.Environment, config.MetricsBackendConfig, string, int64, int64, int) (string, error) {
	panic("the alert probe only uses instant queries")
}

func (s *alertStubTransport) Query(context.Context, *domain.Environment, config.MetricsBackendConfig, string) (string, error) {
	return s.response, nil
}

func alertFixture() (*config.MetricsHistoryConfig, *alertStubTransport, *PrometheusResourceAlertProbe, *domain.Environment) {
	history := config.Defaults().Oops.Metrics.History
	history.IntervalSeconds = 30
	transport := &alertStubTransport{response: `{"status":"success","data":{"resultType":"vector","result":[]}}`}
	probe := NewPrometheusResourceAlertProbe(transport, history)
	return &history, transport, probe, &domain.Environment{Name: "prod"}
}

func TestMemoryQueryAsksWhetherUsageNeverDroppedBelowThreshold(t *testing.T) {
	_, _, probe, _ := alertFixture()
	query := probe.buildQuery(`namespace="ns"`, domain.ResourceMetricMemory, 1000, 5*time.Minute)
	if !strings.HasPrefix(query, "min_over_time(") {
		t.Fatalf("query: %s", query)
	}
	if !strings.Contains(query, `sum by (pod) (container_memory_working_set_bytes{namespace="ns"})`) {
		t.Fatalf("query: %s", query)
	}
	if !strings.Contains(query, "[300s:30s]") {
		t.Fatalf("query: %s", query)
	}
	if !strings.HasSuffix(query, "> 1000") {
		t.Fatalf("query: %s", query)
	}
}

func TestCPUQueryRatesTheCounterAndConvertsToMillicores(t *testing.T) {
	_, _, probe, _ := alertFixture()
	query := probe.buildQuery(`namespace="ns"`, domain.ResourceMetricCPU, 950, 10*time.Minute)
	if !strings.Contains(query, `rate(container_cpu_usage_seconds_total{namespace="ns"}[60s])`) {
		t.Fatalf("query: %s", query)
	}
	if !strings.Contains(query, "* 1000") {
		t.Fatalf("query: %s", query)
	}
	if !strings.Contains(query, "[600s:30s]") {
		t.Fatalf("query: %s", query)
	}
}

func TestWindowNeverFallsBelowTwoScrapeIntervals(t *testing.T) {
	_, _, probe, _ := alertFixture()
	query := probe.buildQuery(`namespace="ns"`, domain.ResourceMetricMemory, 1, 10*time.Second)
	if !strings.Contains(query, "[60s:30s]") {
		t.Fatalf("query: %s", query)
	}
}

func TestReadsPodNamesOutOfVectorResult(t *testing.T) {
	_, transport, probe, environment := alertFixture()
	transport.response = `{"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"pod":"my-app-0","namespace":"ns"},"value":[1700000000,"1500"]},
                  {"metric":{"pod":"my-app-2","namespace":"ns"},"value":[1700000000,"1600"]}
                ]}}`

	pods, err := probe.PodsSustainedAbove(context.Background(), environment, "ns", "my-app", domain.ResourceMetricCPU, 950, 10*time.Minute)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(pods) != 2 || pods[0] != "my-app-0" || pods[1] != "my-app-2" {
		t.Fatalf("pods = %v", pods)
	}
}

func TestEmptyResultMeansNothingIsFiring(t *testing.T) {
	_, _, probe, environment := alertFixture()
	pods, err := probe.PodsSustainedAbove(context.Background(), environment, "ns", "my-app", domain.ResourceMetricMemory, 1, 5*time.Minute)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	if len(pods) != 0 {
		t.Fatalf("pods = %v", pods)
	}
}

func TestRejectsNamesThatWouldEscapeTheMatcher(t *testing.T) {
	_, _, probe, environment := alertFixture()
	_, err := probe.PodsSustainedAbove(context.Background(), environment, `ns"} or up{`, "my-app", domain.ResourceMetricCPU, 1, 5*time.Minute)
	if err == nil {
		t.Fatal("expected invalid namespace to be rejected")
	}
}

func TestReportsMonitoringAsUnavailableWhenNoBackendIsConfigured(t *testing.T) {
	history, _, _, environment := alertFixture()
	history.Backend.Namespace = ""
	probe := NewPrometheusResourceAlertProbe(&alertStubTransport{}, *history)

	_, err := probe.PodsSustainedAbove(context.Background(), environment, "ns", "my-app", domain.ResourceMetricCPU, 1, 5*time.Minute)
	if err == nil {
		t.Fatal("expected monitoring not available")
	}
	if !bizerr.IsCode(err, bizerr.CodeMonitoringNotAvailable) {
		t.Fatalf("error = %v", err)
	}
}
