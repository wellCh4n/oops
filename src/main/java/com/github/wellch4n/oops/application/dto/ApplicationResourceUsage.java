package com.github.wellch4n.oops.application.dto;

/**
 * Aggregated resource allocation and usage for one application in one environment over a time window.
 *
 * <p>All quantities are totals across the application's configured replicas in the environment. Effective allocation
 * prefers the configured {@code request} and falls back to {@code limit} when request is omitted, matching Kubernetes
 * scheduling defaults.
 */
public record ApplicationResourceUsage(
        String namespace,
        String applicationName,
        String description,
        String icon,
        String owner,
        String ownerName,
        Integer replicas,
        int reportedPods,
        Long cpuAllocatedMillis,
        Long cpuRequestMillis,
        Long cpuLimitMillis,
        boolean cpuAllocatedFromLimit,
        Long cpuAvgMillis,
        Long cpuPeakMillis,
        Double cpuAvgUtilizationPercent,
        Double cpuPeakUtilizationPercent,
        Long cpuAvgIdleMillis,
        Long cpuPeakIdleMillis,
        Long memoryAllocatedBytes,
        Long memoryRequestBytes,
        Long memoryLimitBytes,
        boolean memoryAllocatedFromLimit,
        Long memoryAvgBytes,
        Long memoryPeakBytes,
        Double memoryAvgUtilizationPercent,
        Double memoryPeakUtilizationPercent,
        Long memoryAvgIdleBytes,
        Long memoryPeakIdleBytes
) {
}
