package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

/**
 * Internal infrastructure event emitted asynchronously when an application's StatefulSet converges/disappears
 * or one of its Pods enters a fatal waiting state, waking up the rollout scanner immediately.
 */
public record ApplicationWorkloadEvent(String environmentName, String namespace, String applicationName) {
}
