package com.github.wellch4n.oops.application.event;

/**
 * Published asynchronously by a runtime adapter when an application's workload converges, disappears, or enters
 * a fatal pod state, waking up the rollout verification scan without waiting for its next poll tick.
 */
public record ApplicationWorkloadEvent(String environment, String namespace, String applicationName) {
}
