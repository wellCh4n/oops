package metrics

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

type usageStubTransport struct {
	mu             sync.Mutex
	queries        []string
	cpuAvgBody     string
	cpuPeakBody    string
	memoryAvgBody  string
	memoryPeakBody string
}

func newUsageStubTransport() *usageStubTransport {
	return &usageStubTransport{
		cpuAvgBody: `{"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"250.4"]},
                  {"metric":{"namespace":"team-a","pod":"api-1"},"value":[1700000000,"300.6"]},
                  {"metric":{"namespace":"team-a","pod":"oneoff-job-abc"},"value":[1700000000,"50"]}
                ]}}`,
		cpuPeakBody: `{"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"820.2"]}
                ]}}`,
		memoryAvgBody: `{"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"268435456"]}
                ]}}`,
		memoryPeakBody: `{"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"536870912"]}
                ]}}`,
	}
}

func (s *usageStubTransport) QueryRange(context.Context, *domain.Environment, config.MetricsBackendConfig, string, int64, int64, int) (string, error) {
	panic("usage aggregates only run instant queries")
}

func (s *usageStubTransport) Query(_ context.Context, _ *domain.Environment, _ config.MetricsBackendConfig, query string) (string, error) {
	s.mu.Lock()
	s.queries = append(s.queries, query)
	s.mu.Unlock()
	if strings.Contains(query, "container_cpu_usage_seconds_total") {
		if strings.HasPrefix(query, "max_over_time(") {
			return s.cpuPeakBody, nil
		}
		return s.cpuAvgBody, nil
	}
	if strings.Contains(query, "max_over_time(") {
		return s.memoryPeakBody, nil
	}
	return s.memoryAvgBody, nil
}

func usageFixture() (*config.MetricsHistoryConfig, *usageStubTransport, *PrometheusEnvironmentResourceUsageProvider, *domain.Environment) {
	history := config.Defaults().Oops.Metrics.History
	history.IntervalSeconds = 30
	transport := newUsageStubTransport()
	provider := NewPrometheusEnvironmentResourceUsageProvider(transport, history)
	return &history, transport, provider, &domain.Environment{Name: "prod"}
}

func TestGroupsStatefulSetReplicasByApplicationAndSkipsNonStatefulSetPods(t *testing.T) {
	_, transport, provider, environment := usageFixture()

	result, err := provider.Query(context.Background(), environment, 24*time.Hour)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(transport.queries) != 4 {
		t.Fatalf("queries = %d, want 4", len(transport.queries))
	}
	if len(result) != 1 {
		t.Fatalf("applications = %d, want 1", len(result))
	}
	apiReplicas := result[port.ApplicationKey{Namespace: "team-a", ApplicationName: "api"}]
	if len(apiReplicas) != 2 {
		t.Fatalf("replicas = %d, want 2", len(apiReplicas))
	}

	replica0 := findReplica(t, apiReplicas, 0)
	assertInt64(t, replica0.CPUAvgMillis, 250)
	assertInt64(t, replica0.CPUPeakMillis, 820)
	assertInt64(t, replica0.MemAvgBytes, 268_435_456)
	assertInt64(t, replica0.MemPeakBytes, 536_870_912)

	replica1 := findReplica(t, apiReplicas, 1)
	assertInt64(t, replica1.CPUAvgMillis, 301)
	if replica1.CPUPeakMillis != nil || replica1.MemAvgBytes != nil || replica1.MemPeakBytes != nil {
		t.Fatalf("replica 1 missing metrics should stay nil: %+v", replica1)
	}
}

func TestQueriesFilterOutRollupAndPauseContainersAndScaleSubqueryStep(t *testing.T) {
	_, _, provider, _ := usageFixture()
	if got := provider.peakStepSeconds(3600); got != 60 {
		t.Fatalf("peak step 1h = %d", got)
	}
	if got := provider.peakStepSeconds(86_400); got != 360 {
		t.Fatalf("peak step 1d = %d", got)
	}
	if got := provider.peakStepSeconds(7 * 86_400); got != 2520 {
		t.Fatalf("peak step 7d = %d", got)
	}

	cpuAvg := provider.cpuAvgQuery(86_400)
	if !strings.Contains(cpuAvg, "sum by (namespace, pod)") {
		t.Fatalf("cpu avg: %s", cpuAvg)
	}
	if !strings.Contains(cpuAvg, `container!="",container!="POD"`) {
		t.Fatalf("cpu avg missing container filter: %s", cpuAvg)
	}
	if !strings.Contains(cpuAvg, "[86400s]") {
		t.Fatalf("cpu avg missing window: %s", cpuAvg)
	}

	cpuPeak := provider.cpuPeakQuery(86_400, 360)
	if !strings.HasPrefix(cpuPeak, "max_over_time(") {
		t.Fatalf("cpu peak: %s", cpuPeak)
	}
	if !strings.Contains(cpuPeak, "[360s]") {
		t.Fatalf("cpu peak missing rate window: %s", cpuPeak)
	}
	if !strings.Contains(cpuPeak, "[86400s:360s]") {
		t.Fatalf("cpu peak missing subquery: %s", cpuPeak)
	}
}

func TestSkipsNanNegativeAndIncompleteVectorEntries(t *testing.T) {
	parsed, err := parseVector(`{"status":"success","data":{"result":[
                  {"metric":{"namespace":"team-a","pod":"good-0"},"value":[1700000000,"42.5"]},
                  {"metric":{"namespace":"team-a","pod":"nan-0"},"value":[1700000000,"NaN"]},
                  {"metric":{"namespace":"team-a","pod":"neg-0"},"value":[1700000000,"-5"]},
                  {"metric":{"namespace":"team-a"},"value":[1700000000,"10"]}
                ]}}`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("parsed = %d, want 1", len(parsed))
	}
	if parsed[podKey{Namespace: "team-a", PodName: "good-0"}] != 42.5 {
		t.Fatalf("value = %v", parsed[podKey{Namespace: "team-a", PodName: "good-0"}])
	}
}

func TestSurfacesMonitoringNotAvailableWhenBackendDisabled(t *testing.T) {
	history, _, _, environment := usageFixture()
	history.Backend.Namespace = ""
	provider := NewPrometheusEnvironmentResourceUsageProvider(newUsageStubTransport(), *history)

	_, err := provider.Query(context.Background(), environment, 24*time.Hour)
	if err == nil {
		t.Fatal("expected monitoring not available")
	}
	if !bizerr.IsCode(err, bizerr.CodeMonitoringNotAvailable) {
		t.Fatalf("error = %v", err)
	}
}

func TestSurfacesBackendQueryError(t *testing.T) {
	_, transport, provider, environment := usageFixture()
	transport.cpuAvgBody = `{"status":"error","errorType":"bad_data","error":"parse error"}`

	_, err := provider.Query(context.Background(), environment, 24*time.Hour)
	if err == nil {
		t.Fatal("expected query error")
	}
	if !strings.Contains(err.Error(), "parse error") {
		t.Fatalf("error = %v", err)
	}
}

func findReplica(t *testing.T, replicas []port.ReplicaUsageStats, ordinal int) port.ReplicaUsageStats {
	t.Helper()
	for _, replica := range replicas {
		if replica.Ordinal == ordinal {
			return replica
		}
	}
	t.Fatalf("missing replica %d", ordinal)
	return port.ReplicaUsageStats{}
}

func assertInt64(t *testing.T, got *int64, want int64) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("got %v, want %d", got, want)
	}
}
