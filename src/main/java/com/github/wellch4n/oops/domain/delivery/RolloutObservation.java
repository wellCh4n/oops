package com.github.wellch4n.oops.domain.delivery;

/**
 * Domain view of one rollout health check, fed into {@link Pipeline#evaluateRollout(RolloutObservation)}.
 */
public record RolloutObservation(
        boolean workloadMissing,
        RolloutProgress progress,
        String failureReason,
        boolean timedOut
) {
    public boolean hasFailure() {
        return failureReason != null && !failureReason.isBlank();
    }
}
