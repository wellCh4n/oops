package com.github.wellch4n.oops.domain.application;

/**
 * Total allocatable CPU and memory capacity of an environment's cluster, used to normalize CPU and memory idle
 * quantities against the cluster's real hardware ratio rather than a hardcoded constant.
 */
public record ClusterResourceCapacity(
        Long cpuAllocatableMillis,
        Long memoryAllocatableBytes
) {

    public static final ClusterResourceCapacity UNAVAILABLE = new ClusterResourceCapacity(null, null);

    public boolean hasCpuCapacity() {
        return cpuAllocatableMillis != null && cpuAllocatableMillis > 0L;
    }

    public boolean hasMemoryCapacity() {
        return memoryAllocatableBytes != null && memoryAllocatableBytes > 0L;
    }

    public boolean isAvailable() {
        return hasCpuCapacity() && hasMemoryCapacity();
    }
}
