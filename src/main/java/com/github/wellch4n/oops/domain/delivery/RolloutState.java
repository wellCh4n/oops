package com.github.wellch4n.oops.domain.delivery;

import com.fasterxml.jackson.annotation.JsonIgnore;
import com.github.wellch4n.oops.domain.shared.PipelineTriggerType;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.shared.exception.BizException;

/**
 * Value object capturing the state and transition invariants of a canary rollout.
 * {@code targetReplicas} is the desired number of pods running the new version ({@code 0..totalReplicas}).
 */
public record RolloutState(
        int totalReplicas,
        int targetReplicas,
        String previousRevision,
        String previousArtifact
) {
    /**
     * Plans the initial canary step from the requested strategy and live workload baseline.
     * Returns {@code null} when a full rollout should run (strategy is FULL, rollback, single replica,
     * no existing workload, or baseline is not fully ready on a single revision).
     */
    public static RolloutState plan(RolloutStrategy strategy,
                                    PipelineTriggerType triggerType,
                                    int desiredReplicas,
                                    WorkloadBaseline baseline) {
        if (strategy != RolloutStrategy.CANARY
                || triggerType == PipelineTriggerType.ROLLBACK
                || desiredReplicas <= 1
                || baseline == null
                || !baseline.isReadyForCanary(desiredReplicas)) {
            return null;
        }
        return new RolloutState(desiredReplicas, 1, baseline.currentRevision(), baseline.currentArtifact());
    }

    @JsonIgnore
    public boolean isAborting() {
        return targetReplicas <= 0;
    }

    @JsonIgnore
    public boolean isFullRollout() {
        return targetReplicas >= totalReplicas;
    }

    @JsonIgnore
    public boolean isCanaryStep() {
        return targetReplicas > 0 && targetReplicas < totalReplicas;
    }

    public RolloutState withFull() {
        return new RolloutState(totalReplicas, totalReplicas, previousRevision, previousArtifact);
    }

    public RolloutState advanceTo(int newTargetReplicas) {
        if (newTargetReplicas < 0 || newTargetReplicas > totalReplicas) {
            throw new BizException("Target replicas must be between 0 and " + totalReplicas);
        }
        if (newTargetReplicas > 0 && newTargetReplicas < targetReplicas) {
            throw new BizException("Canary rollout can only scale forward or abort to 0");
        }
        return new RolloutState(totalReplicas, newTargetReplicas, previousRevision, previousArtifact);
    }
}
