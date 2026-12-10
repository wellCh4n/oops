package com.github.wellch4n.oops.application.dto;

/**
 * Instantaneous CPU and memory usage for a single cluster node as reported by Kubernetes metrics-server.
 *
 * @param nodeName    Kubernetes node name
 * @param cpuMillis   current CPU usage in millicores (e.g. 230 == 0.23 cores)
 * @param memoryBytes current memory usage in bytes
 */
public record NodeMetricSnapshot(String nodeName, long cpuMillis, long memoryBytes) {
}
