package com.github.wellch4n.oops.application.dto;

import java.util.List;

public record EnvironmentResourceUsageReport(
        String environment,
        String range,
        Long clusterCpuAllocatableMillis,
        Long clusterMemoryAllocatableBytes,
        List<ApplicationResourceUsage> applications
) {
}
