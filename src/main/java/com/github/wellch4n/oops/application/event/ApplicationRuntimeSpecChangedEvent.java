package com.github.wellch4n.oops.application.event;

/**
 * Published asynchronously by a runtime adapter when an existing application workload's live runtime spec
 * ({@code replicas} or main-container CPU/memory requests/limits) changes in the cluster, so OOPS can keep its
 * persisted runtime spec aligned with out-of-band cluster edits.
 */
public record ApplicationRuntimeSpecChangedEvent(
        String environment,
        String namespace,
        String applicationName,
        String uid,
        Long generation,
        Integer replicas,
        String cpuRequest,
        String cpuLimit,
        String memoryRequest,
        String memoryLimit
) {
}
