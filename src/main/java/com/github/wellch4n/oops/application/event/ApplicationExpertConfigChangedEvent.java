package com.github.wellch4n.oops.application.event;

import java.util.List;

/**
 * Published asynchronously by a runtime adapter when an existing application workload's cluster-backed expert config
 * ({@code serviceAccountName}, {@code priorityClassName}, or required hostname node affinity) changes in the cluster,
 * so OOPS can keep its persisted expert config aligned with out-of-band cluster edits.
 */
public record ApplicationExpertConfigChangedEvent(
        String environment,
        String namespace,
        String applicationName,
        String uid,
        Long generation,
        String serviceAccountName,
        boolean priorityManaged,
        String priority,
        boolean nodeNamesManaged,
        List<String> nodeNames
) {
}
