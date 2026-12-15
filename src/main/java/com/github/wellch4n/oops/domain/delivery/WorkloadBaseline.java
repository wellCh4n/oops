package com.github.wellch4n.oops.domain.delivery;

/**
 * Snapshot of the currently running workload before a deploy, used by {@link RolloutState#plan}
 * to decide whether a canary rollout can safely start on top of a healthy baseline.
 */
public record WorkloadBaseline(
        int specReplicas,
        int readyReplicas,
        String currentRevision,
        String updateRevision,
        String currentArtifact
) {
    public boolean isReadyForCanary(int desiredReplicas) {
        return specReplicas == desiredReplicas
                && readyReplicas == desiredReplicas
                && isNotBlank(currentRevision)
                && (!isNotBlank(updateRevision) || currentRevision.equals(updateRevision));
    }

    private static boolean isNotBlank(String value) {
        return value != null && !value.isBlank();
    }
}
