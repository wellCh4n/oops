package com.github.wellch4n.oops.application.event;

/**
 * Published when an environment is created, its cluster connection or work namespace changes, or it is deleted,
 * so in-process runtime caches can reconcile immediately on the handling node while peer nodes reconcile via
 * periodic DB checks and connection fingerprint comparison on access.
 */
public record EnvironmentConfigChangedEvent(String environment) {
}
