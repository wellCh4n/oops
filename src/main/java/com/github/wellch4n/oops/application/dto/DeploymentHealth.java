package com.github.wellch4n.oops.application.dto;

import com.github.wellch4n.oops.domain.delivery.RolloutObservation;
import com.github.wellch4n.oops.domain.delivery.RolloutProgress;
import java.time.Duration;
import java.time.Instant;

/**
 * Post-deploy rollout snapshot of an application's StatefulSet, mapped to {@link RolloutObservation}
 * so the {@link com.github.wellch4n.oops.domain.delivery.Pipeline} aggregate decides the next transition.
 */
public record DeploymentHealth(
        boolean workloadMissing,
        RolloutProgress progress,
        Integer desiredReplicas,
        Integer readyReplicas,
        String failureReason,
        Instant notReadySince
) {
    public boolean rolloutComplete() {
        return progress == RolloutProgress.CONVERGED || progress == RolloutProgress.NO_CHANGE;
    }

    public boolean hasFailure() {
        return failureReason != null && !failureReason.isBlank();
    }

    public boolean notReadyLongerThan(Instant now, Duration timeout) {
        return notReadySince != null && !notReadySince.plus(timeout).isAfter(now);
    }

    public RolloutObservation toObservation(Instant now, Duration timeout) {
        return new RolloutObservation(workloadMissing, progress, failureReason, notReadyLongerThan(now, timeout));
    }
}
