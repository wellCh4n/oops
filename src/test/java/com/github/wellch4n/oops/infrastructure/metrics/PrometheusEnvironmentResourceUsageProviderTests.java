package com.github.wellch4n.oops.infrastructure.metrics;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider.ApplicationKey;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider.ReplicaUsageStats;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.config.MetricsHistoryProperties;
import com.github.wellch4n.oops.infrastructure.metrics.PrometheusEnvironmentResourceUsageProvider.PodKey;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CopyOnWriteArrayList;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class PrometheusEnvironmentResourceUsageProviderTests {

    private static final class StubTransport implements PrometheusQueryTransport {

        private final List<String> queries = new CopyOnWriteArrayList<>();
        private String cpuAvgBody = """
                {"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"250.4"]},
                  {"metric":{"namespace":"team-a","pod":"api-1"},"value":[1700000000,"300.6"]},
                  {"metric":{"namespace":"team-a","pod":"oneoff-job-abc"},"value":[1700000000,"50"]}
                ]}}""";
        private String cpuPeakBody = """
                {"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"820.2"]}
                ]}}""";
        private String memoryAvgBody = """
                {"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"268435456"]}
                ]}}""";
        private String memoryPeakBody = """
                {"status":"success","data":{"resultType":"vector","result":[
                  {"metric":{"namespace":"team-a","pod":"api-0"},"value":[1700000000,"536870912"]}
                ]}}""";

        @Override
        public String queryRange(Environment environment, MetricsHistoryProperties.Backend backend,
                                 String query, long start, long end, int step) {
            throw new UnsupportedOperationException("usage aggregates only run instant queries");
        }

        @Override
        public String query(Environment environment, MetricsHistoryProperties.Backend backend, String query) {
            queries.add(query);
            if (query.contains("container_cpu_usage_seconds_total")) {
                return query.startsWith("max_over_time(") ? cpuPeakBody : cpuAvgBody;
            }
            return query.contains("max_over_time(") ? memoryPeakBody : memoryAvgBody;
        }
    }

    private MetricsHistoryProperties properties;
    private StubTransport transport;
    private PrometheusEnvironmentResourceUsageProvider provider;
    private Environment environment;

    @BeforeEach
    void setUp() {
        properties = new MetricsHistoryProperties();
        properties.setIntervalSeconds(30);
        transport = new StubTransport();
        provider = new PrometheusEnvironmentResourceUsageProvider(transport, properties);

        environment = new Environment();
        environment.setName("prod");
    }

    @Test
    void groupsStatefulSetReplicasByApplicationAndSkipsNonStatefulSetPods() {
        Map<ApplicationKey, List<ReplicaUsageStats>> result = provider.query(environment, Duration.ofHours(24));

        assertEquals(4, transport.queries.size());
        assertEquals(1, result.size());
        List<ReplicaUsageStats> apiReplicas = result.get(new ApplicationKey("team-a", "api"));
        assertEquals(2, apiReplicas.size());

        ReplicaUsageStats replica0 = apiReplicas.stream().filter(r -> r.ordinal() == 0).findFirst().orElseThrow();
        assertEquals(250L, replica0.cpuAvgMillis());
        assertEquals(820L, replica0.cpuPeakMillis());
        assertEquals(268_435_456L, replica0.memoryAvgBytes());
        assertEquals(536_870_912L, replica0.memoryPeakBytes());

        ReplicaUsageStats replica1 = apiReplicas.stream().filter(r -> r.ordinal() == 1).findFirst().orElseThrow();
        assertEquals(301L, replica1.cpuAvgMillis());
        assertNull(replica1.cpuPeakMillis());
        assertNull(replica1.memoryAvgBytes());
        assertNull(replica1.memoryPeakBytes());
    }

    @Test
    void queriesFilterOutRollupAndPauseContainersAndScaleSubqueryStep() {
        assertEquals(60L, provider.peakStepSeconds(3600L));
        assertEquals(360L, provider.peakStepSeconds(86_400L));
        assertEquals(2520L, provider.peakStepSeconds(7L * 86_400L));

        String cpuAvg = provider.cpuAvgQuery(86_400L);
        assertTrue(cpuAvg.contains("sum by (namespace, pod)"), cpuAvg);
        assertTrue(cpuAvg.contains("container!=\"\",container!=\"POD\""), cpuAvg);
        assertTrue(cpuAvg.contains("[86400s]"), cpuAvg);

        String cpuPeak = provider.cpuPeakQuery(86_400L, 360L);
        assertTrue(cpuPeak.startsWith("max_over_time("), cpuPeak);
        assertTrue(cpuPeak.contains("[360s]"), cpuPeak);
        assertTrue(cpuPeak.contains("[86400s:360s]"), cpuPeak);
    }

    @Test
    void skipsNanNegativeAndIncompleteVectorEntries() {
        Map<PodKey, Double> parsed = PrometheusEnvironmentResourceUsageProvider.parseVector("""
                {"status":"success","data":{"result":[
                  {"metric":{"namespace":"team-a","pod":"good-0"},"value":[1700000000,"42.5"]},
                  {"metric":{"namespace":"team-a","pod":"nan-0"},"value":[1700000000,"NaN"]},
                  {"metric":{"namespace":"team-a","pod":"neg-0"},"value":[1700000000,"-5"]},
                  {"metric":{"namespace":"team-a"},"value":[1700000000,"10"]}
                ]}}""");

        assertEquals(1, parsed.size());
        assertEquals(42.5d, parsed.get(new PodKey("team-a", "good-0")));
    }

    @Test
    void surfacesMonitoringNotAvailableWhenBackendDisabled() {
        properties.getBackend().setNamespace("");

        BizException exception = assertThrows(BizException.class,
                () -> provider.query(environment, Duration.ofHours(24)));
        assertEquals(MonitoringErrors.NOT_AVAILABLE, exception.getMessage());
    }

    @Test
    void surfacesBackendQueryError() {
        transport.cpuAvgBody = """
                {"status":"error","errorType":"bad_data","error":"parse error"}""";

        BizException exception = assertThrows(BizException.class,
                () -> provider.query(environment, Duration.ofHours(24)));
        assertTrue(exception.getMessage().contains("parse error"), exception.getMessage());
    }
}
