package com.github.wellch4n.oops.infrastructure.metrics;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.config.MetricsHistoryProperties;
import com.github.wellch4n.oops.infrastructure.metrics.PrometheusSelectors.StatefulSetPod;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import org.springframework.stereotype.Component;

/**
 * Fetches cluster-wide per-replica CPU and memory aggregates (average and peak over a window) using four parallel
 * instant PromQL queries, translating Kubernetes StatefulSet pod names into application-keyed replica stats so the
 * application layer stays free of pod-naming details.
 */
@Component
public class PrometheusEnvironmentResourceUsageProvider implements EnvironmentResourceUsageProvider {

    private static final ObjectMapper OBJECT_MAPPER = new ObjectMapper();
    private static final int MAX_PEAK_SUBQUERY_STEPS = 240;

    record PodKey(String namespace, String podName) {
    }

    private final PrometheusQueryTransport transport;
    private final MetricsHistoryProperties properties;

    PrometheusEnvironmentResourceUsageProvider(PrometheusQueryTransport transport,
                                               MetricsHistoryProperties properties) {
        this.transport = transport;
        this.properties = properties;
    }

    @Override
    public Map<ApplicationKey, List<ReplicaUsageStats>> query(Environment environment, Duration window) {
        MetricsHistoryProperties.Backend backend = properties.getBackend();
        if (!backend.isConfigured()) {
            throw new BizException(MonitoringErrors.NOT_AVAILABLE);
        }

        long windowSeconds = Math.max(2L * Math.max(1, properties.getIntervalSeconds()), window.toSeconds());
        long peakStepSeconds = peakStepSeconds(windowSeconds);

        try (ExecutorService executor = Executors.newVirtualThreadPerTaskExecutor()) {
            Future<Map<PodKey, Double>> cpuAvgFuture = executor.submit(() ->
                    fetchVector(environment, backend, cpuAvgQuery(windowSeconds)));
            Future<Map<PodKey, Double>> cpuPeakFuture = executor.submit(() ->
                    fetchVector(environment, backend, cpuPeakQuery(windowSeconds, peakStepSeconds)));
            Future<Map<PodKey, Double>> memoryAvgFuture = executor.submit(() ->
                    fetchVector(environment, backend, memoryAvgQuery(windowSeconds)));
            Future<Map<PodKey, Double>> memoryPeakFuture = executor.submit(() ->
                    fetchVector(environment, backend, memoryPeakQuery(windowSeconds)));

            Map<PodKey, Double> cpuAvg = await(cpuAvgFuture);
            Map<PodKey, Double> cpuPeak = await(cpuPeakFuture);
            Map<PodKey, Double> memoryAvg = await(memoryAvgFuture);
            Map<PodKey, Double> memoryPeak = await(memoryPeakFuture);
            return mergeByApplication(cpuAvg, cpuPeak, memoryAvg, memoryPeak);
        }
    }

    /**
     * Subquery step for CPU peak is scaled with the window so the backend evaluates at most
     * {@value #MAX_PEAK_SUBQUERY_STEPS} points even on a 7-day window, and at least two scrape intervals so
     * {@code rate} always has two samples to subtract.
     */
    long peakStepSeconds(long windowSeconds) {
        int interval = Math.max(1, properties.getIntervalSeconds());
        long ideal = windowSeconds / MAX_PEAK_SUBQUERY_STEPS;
        long intervalsPerStep = Math.max(2L, (ideal + interval - 1) / interval);
        return intervalsPerStep * interval;
    }

    String cpuAvgQuery(long windowSeconds) {
        return "sum by (namespace, pod) (rate(container_cpu_usage_seconds_total{"
                + PrometheusSelectors.CONTAINER_FILTER + "}[" + windowSeconds + "s])) * 1000";
    }

    String cpuPeakQuery(long windowSeconds, long stepSeconds) {
        String perPod = "sum by (namespace, pod) (rate(container_cpu_usage_seconds_total{"
                + PrometheusSelectors.CONTAINER_FILTER + "}[" + stepSeconds + "s]))";
        return "max_over_time((" + perPod + ")[" + windowSeconds + "s:" + stepSeconds + "s]) * 1000";
    }

    String memoryAvgQuery(long windowSeconds) {
        return "sum by (namespace, pod) (avg_over_time(container_memory_working_set_bytes{"
                + PrometheusSelectors.CONTAINER_FILTER + "}[" + windowSeconds + "s]))";
    }

    String memoryPeakQuery(long windowSeconds) {
        return "sum by (namespace, pod) (max_over_time(container_memory_working_set_bytes{"
                + PrometheusSelectors.CONTAINER_FILTER + "}[" + windowSeconds + "s]))";
    }

    private Map<PodKey, Double> fetchVector(Environment environment,
                                            MetricsHistoryProperties.Backend backend,
                                            String query) {
        return parseVector(transport.query(environment, backend, query));
    }

    private <T> T await(Future<T> future) {
        try {
            return future.get();
        } catch (InterruptedException exception) {
            Thread.currentThread().interrupt();
            throw new BizException("Monitoring query interrupted", exception);
        } catch (ExecutionException exception) {
            Throwable cause = exception.getCause();
            if (cause instanceof BizException bizException) {
                throw bizException;
            }
            if (cause instanceof RuntimeException runtimeException) {
                throw runtimeException;
            }
            throw new BizException("Monitoring query failed: " + cause.getMessage(), cause);
        }
    }

    static Map<PodKey, Double> parseVector(String body) {
        JsonNode root;
        try {
            root = OBJECT_MAPPER.readTree(body);
        } catch (Exception exception) {
            throw new BizException("Monitoring backend returned a malformed response", exception);
        }
        if (!"success".equals(root.path("status").asText())) {
            String error = root.path("error").asText("unknown error");
            throw new BizException("Monitoring query rejected: " + error);
        }

        Map<PodKey, Double> byPod = new LinkedHashMap<>();
        for (JsonNode series : root.path("data").path("result")) {
            JsonNode metric = series.path("metric");
            String namespace = metric.path("namespace").asText(null);
            String podName = metric.path("pod").asText(null);
            if (namespace == null || namespace.isBlank() || podName == null || podName.isBlank()) {
                continue;
            }
            JsonNode value = series.path("value");
            if (!value.isArray() || value.size() < 2) {
                continue;
            }
            double reading = value.get(1).asDouble(Double.NaN);
            if (!Double.isFinite(reading) || reading < 0d) {
                continue;
            }
            byPod.put(new PodKey(namespace, podName), reading);
        }
        return byPod;
    }

    static Map<ApplicationKey, List<ReplicaUsageStats>> mergeByApplication(Map<PodKey, Double> cpuAvg,
                                                                           Map<PodKey, Double> cpuPeak,
                                                                           Map<PodKey, Double> memoryAvg,
                                                                           Map<PodKey, Double> memoryPeak) {
        Set<PodKey> keys = new LinkedHashSet<>();
        keys.addAll(cpuAvg.keySet());
        keys.addAll(cpuPeak.keySet());
        keys.addAll(memoryAvg.keySet());
        keys.addAll(memoryPeak.keySet());

        Map<ApplicationKey, List<ReplicaUsageStats>> grouped = new LinkedHashMap<>();
        for (PodKey key : keys) {
            StatefulSetPod pod = PrometheusSelectors.parseStatefulSetPod(key.podName());
            if (pod == null) {
                continue;
            }
            ApplicationKey appKey = new ApplicationKey(key.namespace(), pod.applicationName());
            grouped.computeIfAbsent(appKey, ignored -> new ArrayList<>())
                    .add(new ReplicaUsageStats(
                            pod.ordinal(),
                            toRoundedLong(cpuAvg.get(key)),
                            toRoundedLong(cpuPeak.get(key)),
                            toRoundedLong(memoryAvg.get(key)),
                            toRoundedLong(memoryPeak.get(key))
                    ));
        }
        return grouped;
    }

    private static Long toRoundedLong(Double value) {
        return value == null ? null : Math.round(value);
    }
}
