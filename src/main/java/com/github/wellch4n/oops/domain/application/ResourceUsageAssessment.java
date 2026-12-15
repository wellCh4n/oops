package com.github.wellch4n.oops.domain.application;

/**
 * Domain evaluation comparing an application's effective allocation against observed CPU and memory usage, producing
 * utilization percentages, idle capacity, and normalized composite waste scores.
 */
public record ResourceUsageAssessment(
        ApplicationResourceAllocation allocation,
        int reportedPods,
        Long cpuAvgMillis,
        Long cpuPeakMillis,
        Double cpuAvgUtilizationPercent,
        Double cpuPeakUtilizationPercent,
        Long cpuAvgIdleMillis,
        Long cpuPeakIdleMillis,
        Long memoryAvgBytes,
        Long memoryPeakBytes,
        Double memoryAvgUtilizationPercent,
        Double memoryPeakUtilizationPercent,
        Long memoryAvgIdleBytes,
        Long memoryPeakIdleBytes
) {

    private static final double BYTES_PER_GIB = 1024d * 1024d * 1024d;
    /** Fallback weight when cluster node capacity cannot be read: 1 CPU core = 4 GiB memory. */
    private static final double FALLBACK_MEMORY_GIB_PER_CPU_CORE = 4d;

    public static ResourceUsageAssessment assess(ApplicationResourceAllocation allocation,
                                                 int reportedPods,
                                                 Long cpuAvgMillis,
                                                 Long cpuPeakMillis,
                                                 Long memoryAvgBytes,
                                                 Long memoryPeakBytes) {
        ApplicationResourceAllocation effective = allocation != null
                ? allocation
                : ApplicationResourceAllocation.UNCONFIGURED;

        return new ResourceUsageAssessment(
                effective,
                reportedPods,
                cpuAvgMillis,
                cpuPeakMillis,
                utilizationPercent(cpuAvgMillis, effective.cpuAllocatedMillis()),
                utilizationPercent(cpuPeakMillis, effective.cpuAllocatedMillis()),
                idleAmount(cpuAvgMillis, effective.cpuAllocatedMillis()),
                idleAmount(cpuPeakMillis, effective.cpuAllocatedMillis()),
                memoryAvgBytes,
                memoryPeakBytes,
                utilizationPercent(memoryAvgBytes, effective.memoryAllocatedBytes()),
                utilizationPercent(memoryPeakBytes, effective.memoryAllocatedBytes()),
                idleAmount(memoryAvgBytes, effective.memoryAllocatedBytes()),
                idleAmount(memoryPeakBytes, effective.memoryAllocatedBytes())
        );
    }

    /**
     * Ordering tier for default peak-based waste ranking:
     * 0 = has idle measurement, 1 = allocated without metrics, 2 = metrics without allocation, 3 = neither.
     */
    public int rankingTier() {
        if (effectivePeakCpuIdle() != null || effectivePeakMemoryIdle() != null) {
            return 0;
        }
        if (allocation.hasAllocation()) {
            return 1;
        }
        if (reportedPods > 0) {
            return 2;
        }
        return 3;
    }

    /**
     * Composite idle score using peak usage (safe reclaimable headroom), normalized against the cluster's real
     * allocatable CPU/memory ratio when available.
     */
    public double peakWasteScore(ClusterResourceCapacity capacity) {
        return normalizedScore(effectivePeakCpuIdle(), effectivePeakMemoryIdle(), capacity);
    }

    public double allocatedScore(ClusterResourceCapacity capacity) {
        return normalizedScore(allocation.cpuAllocatedMillis(), allocation.memoryAllocatedBytes(), capacity);
    }

    private Long effectivePeakCpuIdle() {
        return cpuPeakIdleMillis != null ? cpuPeakIdleMillis : cpuAvgIdleMillis;
    }

    private Long effectivePeakMemoryIdle() {
        return memoryPeakIdleBytes != null ? memoryPeakIdleBytes : memoryAvgIdleBytes;
    }

    private static double normalizedScore(Long cpuMillis, Long memoryBytes, ClusterResourceCapacity capacity) {
        if (capacity != null && capacity.isAvailable()) {
            double cpuShare = cpuMillis != null ? (double) cpuMillis / capacity.cpuAllocatableMillis() : 0d;
            double memoryShare = memoryBytes != null ? (double) memoryBytes / capacity.memoryAllocatableBytes() : 0d;
            return cpuShare + memoryShare;
        }
        double cpuCores = cpuMillis != null ? cpuMillis / 1000d : 0d;
        double memoryGib = memoryBytes != null ? memoryBytes / BYTES_PER_GIB : 0d;
        return cpuCores + memoryGib / FALLBACK_MEMORY_GIB_PER_CPU_CORE;
    }

    private static Double utilizationPercent(Long usage, Long allocated) {
        if (usage == null || allocated == null || allocated <= 0L) {
            return null;
        }
        double percent = (usage * 100d) / allocated;
        return Math.round(percent * 10d) / 10d;
    }

    private static Long idleAmount(Long usage, Long allocated) {
        if (usage == null || allocated == null || allocated <= 0L) {
            return null;
        }
        return Math.max(0L, allocated - usage);
    }
}
