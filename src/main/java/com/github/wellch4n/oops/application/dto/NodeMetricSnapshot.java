package com.github.wellch4n.oops.application.dto;

/**
 * Current resource usage and scheduled Pod requests/limits for a single cluster node.
 *
 * @param nodeName           Kubernetes node name
 * @param cpuMillis          current actual CPU usage in millicores (from metrics-server; null if unavailable)
 * @param memoryBytes        current actual memory usage in bytes (from metrics-server; null if unavailable)
 * @param cpuRequestMillis   sum of effective CPU requests of non-terminal Pods on this node (null if unavailable)
 * @param cpuLimitMillis     sum of effective CPU limits of non-terminal Pods on this node (null if unavailable)
 * @param memoryRequestBytes sum of effective memory requests of non-terminal Pods on this node (null if unavailable)
 * @param memoryLimitBytes   sum of effective memory limits of non-terminal Pods on this node (null if unavailable)
 */
public record NodeMetricSnapshot(
        String nodeName,
        Long cpuMillis,
        Long memoryBytes,
        Long cpuRequestMillis,
        Long cpuLimitMillis,
        Long memoryRequestBytes,
        Long memoryLimitBytes
) {
}
