package com.github.wellch4n.oops.domain.delivery;

import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.Map;
import java.util.Set;

public class PipelineStateMachine {

    private static final PipelineStateMachine INSTANCE = new PipelineStateMachine();

    private static final Map<PipelineStatus, Set<PipelineStatus>> ALLOWED_TRANSITIONS =
            new EnumMap<>(PipelineStatus.class);

    static {
        // BUILD_SUCCEEDED straight from INITIALIZED is the MANUAL-mode image publish: it has no build, so
        // it parks where a built pipeline parks and waits for the same deploy call.
        ALLOWED_TRANSITIONS.put(PipelineStatus.INITIALIZED, EnumSet.of(
                PipelineStatus.RUNNING,
                PipelineStatus.BUILD_SUCCEEDED,
                PipelineStatus.DEPLOYING,
                PipelineStatus.ERROR,
                PipelineStatus.STOPPED
        ));
        ALLOWED_TRANSITIONS.put(PipelineStatus.RUNNING, EnumSet.of(
                PipelineStatus.BUILD_SUCCEEDED,
                PipelineStatus.DEPLOYING,
                PipelineStatus.ERROR,
                PipelineStatus.STOPPED
        ));
        ALLOWED_TRANSITIONS.put(PipelineStatus.BUILD_SUCCEEDED, EnumSet.of(
                PipelineStatus.DEPLOYING,
                PipelineStatus.STOPPED
        ));
        ALLOWED_TRANSITIONS.put(PipelineStatus.DEPLOYING, EnumSet.of(
                PipelineStatus.ROLLING_OUT,
                PipelineStatus.PAUSED,
                PipelineStatus.ERROR,
                PipelineStatus.STOPPED
        ));
        ALLOWED_TRANSITIONS.put(PipelineStatus.ROLLING_OUT, EnumSet.of(
                PipelineStatus.PAUSED,
                PipelineStatus.SUCCEEDED,
                PipelineStatus.ERROR,
                PipelineStatus.STOPPED
        ));
        ALLOWED_TRANSITIONS.put(PipelineStatus.PAUSED, EnumSet.of(
                PipelineStatus.DEPLOYING,
                PipelineStatus.STOPPED
        ));
        ALLOWED_TRANSITIONS.put(PipelineStatus.STOPPED, EnumSet.noneOf(PipelineStatus.class));
        ALLOWED_TRANSITIONS.put(PipelineStatus.SUCCEEDED, EnumSet.noneOf(PipelineStatus.class));
        ALLOWED_TRANSITIONS.put(PipelineStatus.ERROR, EnumSet.noneOf(PipelineStatus.class));
    }

    public static PipelineStateMachine getInstance() {
        return INSTANCE;
    }

    public void ensureCanTransition(PipelineStatus current, PipelineStatus target) {
        if (current == null || target == null) {
            throw new BizException("Pipeline status is required");
        }
        if (!ALLOWED_TRANSITIONS.getOrDefault(current, Set.of()).contains(target)) {
            throw new BizException("Illegal pipeline status transition: " + current + " -> " + target);
        }
    }

    public void ensureManualDeployable(PipelineStatus current) {
        if (!PipelineStatus.BUILD_SUCCEEDED.equals(current)) {
            throw new BizException("Pipeline is not in BUILD_SUCCEEDED state");
        }
    }

    /**
     * Manual stop is allowed in non-terminal pre-rollout states and in {@link PipelineStatus#PAUSED} (escape hatch
     * when a paused canary can no longer advance or abort cleanly). It is forbidden while a rollout is actively
     * converging ({@code ROLLING_OUT}) or while a canary deploy/adjustment is being written to the cluster.
     */
    public boolean canUserStop(Pipeline pipeline) {
        if (pipeline == null || pipeline.getStatus() == null) {
            return false;
        }
        PipelineStatus current = pipeline.getStatus();
        if (current == PipelineStatus.ROLLING_OUT || isCanaryDeployInFlight(pipeline)) {
            return false;
        }
        return ALLOWED_TRANSITIONS.getOrDefault(current, Set.of()).contains(PipelineStatus.STOPPED);
    }

    public void ensureCanUserStop(Pipeline pipeline) {
        if (pipeline == null || pipeline.getStatus() == null) {
            throw new BizException("Pipeline status is required");
        }
        if (isCanaryDeployInFlight(pipeline)) {
            throw new BizException("Cannot stop a canary rollout while deploy is in progress");
        }
        if (pipeline.getStatus() == PipelineStatus.ROLLING_OUT) {
            throw new BizException("Illegal pipeline status transition: " + pipeline.getStatus() + " -> STOPPED");
        }
        ensureCanTransition(pipeline.getStatus(), PipelineStatus.STOPPED);
    }

    private boolean isCanaryDeployInFlight(Pipeline pipeline) {
        return pipeline.getStatus() == PipelineStatus.DEPLOYING
                && (pipeline.isCanaryAdjustmentDeploying()
                        || pipeline.effectiveRolloutStrategy() == RolloutStrategy.CANARY);
    }

    /**
     * Stopping an ordinary rolling-out pipeline is forbidden; only a canary rollout actively aborting back to 0
     * replicas may finish as {@link PipelineStatus#STOPPED} once Kubernetes finishes reverting the pods.
     */
    public void ensureCanCompleteAbort(PipelineStatus current, RolloutState rolloutState) {
        if (current != PipelineStatus.ROLLING_OUT || rolloutState == null || !rolloutState.isAborting()) {
            throw new BizException("Only an aborting canary rollout can finish as STOPPED");
        }
    }

    public boolean isTerminal(PipelineStatus status) {
        return PipelineStatus.SUCCEEDED.equals(status)
                || PipelineStatus.ERROR.equals(status)
                || PipelineStatus.STOPPED.equals(status);
    }
}
