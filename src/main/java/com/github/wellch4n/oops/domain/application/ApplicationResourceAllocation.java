package com.github.wellch4n.oops.domain.application;

import com.github.wellch4n.oops.shared.util.ResourceQuantities;

/**
 * Total effective CPU and memory capacity allocated to an application in one environment across its configured
 * replicas.
 *
 * <p>Prefers configured {@code request} and falls back to {@code limit} when request is omitted, matching Kubernetes
 * scheduling admission defaults.
 */
public record ApplicationResourceAllocation(
        Integer replicas,
        Long cpuAllocatedMillis,
        Long cpuRequestMillis,
        Long cpuLimitMillis,
        boolean cpuAllocatedFromLimit,
        Long memoryAllocatedBytes,
        Long memoryRequestBytes,
        Long memoryLimitBytes,
        boolean memoryAllocatedFromLimit
) {

    public static final ApplicationResourceAllocation UNCONFIGURED = new ApplicationResourceAllocation(
            null, null, null, null, false, null, null, null, false);

    public static ApplicationResourceAllocation from(ApplicationRuntimeSpec.EnvironmentConfig spec) {
        if (spec == null) {
            return UNCONFIGURED;
        }
        Integer replicas = spec.getReplicas() != null ? Math.max(0, spec.getReplicas()) : null;
        int activeReplicas = replicas != null ? replicas : 0;

        Long cpuRequestPerPod = positiveOrNull(ResourceQuantities.toMillicores(spec.getCpuRequest()));
        Long cpuLimitPerPod = positiveOrNull(ResourceQuantities.toMillicores(spec.getCpuLimit()));
        Long cpuRequestTotal = scaleByReplicas(cpuRequestPerPod, activeReplicas);
        Long cpuLimitTotal = scaleByReplicas(cpuLimitPerPod, activeReplicas);
        Long cpuAllocated = cpuRequestTotal != null ? cpuRequestTotal : cpuLimitTotal;
        boolean cpuFromLimit = cpuRequestTotal == null && cpuLimitTotal != null;

        Long memoryRequestPerPod = positiveOrNull(ResourceQuantities.toMemoryBytes(spec.getMemoryRequest()));
        Long memoryLimitPerPod = positiveOrNull(ResourceQuantities.toMemoryBytes(spec.getMemoryLimit()));
        Long memoryRequestTotal = scaleByReplicas(memoryRequestPerPod, activeReplicas);
        Long memoryLimitTotal = scaleByReplicas(memoryLimitPerPod, activeReplicas);
        Long memoryAllocated = memoryRequestTotal != null ? memoryRequestTotal : memoryLimitTotal;
        boolean memoryFromLimit = memoryRequestTotal == null && memoryLimitTotal != null;

        return new ApplicationResourceAllocation(
                replicas,
                cpuAllocated,
                cpuRequestTotal,
                cpuLimitTotal,
                cpuFromLimit,
                memoryAllocated,
                memoryRequestTotal,
                memoryLimitTotal,
                memoryFromLimit
        );
    }

    /**
     * Whether a replica at the given StatefulSet ordinal belongs to the application's active replica set. When
     * replicas are explicitly configured, higher ordinals are scaled-down remnants from earlier in the window.
     */
    public boolean includesReplicaOrdinal(int ordinal) {
        return replicas == null || (ordinal >= 0 && ordinal < replicas);
    }

    public boolean hasAllocation() {
        return cpuAllocatedMillis != null || memoryAllocatedBytes != null;
    }

    private static Long positiveOrNull(Long value) {
        return value != null && value > 0L ? value : null;
    }

    private static Long scaleByReplicas(Long perPod, int replicas) {
        if (perPod == null || replicas <= 0) {
            return null;
        }
        return perPod * replicas;
    }
}
