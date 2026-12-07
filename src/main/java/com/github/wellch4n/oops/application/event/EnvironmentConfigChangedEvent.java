package com.github.wellch4n.oops.application.event;

/**
 * Published when an environment is created, its cluster connection/work namespace changes, or it is deleted,
 * so in-process cluster caches (such as Kubernetes informers) can reconcile immediately on the handling node.
 * Peer nodes reconcile via periodic DB checks and fingerprint comparison on access.
 */
public record EnvironmentConfigChangedEvent(String environmentName) {
}
