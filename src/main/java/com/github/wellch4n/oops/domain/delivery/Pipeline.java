package com.github.wellch4n.oops.domain.delivery;

import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.BaseAggregateRoot;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.PipelineTriggerType;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.time.LocalDateTime;
import java.util.List;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
public class Pipeline extends BaseAggregateRoot {
    private static final PipelineStateMachine STATE_MACHINE = PipelineStateMachine.getInstance();

    private String namespace;
    private String applicationName;
    private PipelineStatus status;
    private String artifact;
    private String environment;
    private ApplicationSourceType publishType;
    private PublishConfig publishConfig;
    private PipelineBuildConfig buildConfig;
    private DeployMode deployMode;
    private RolloutStrategy rolloutStrategy;
    private RolloutState rolloutState;
    private String operatorId;
    private String message;
    private PipelineTriggerType triggerType;
    private String rollbackFromPipelineId;
    private LocalDateTime finishedTime;

    public static Pipeline initialize(
            String namespace,
            String applicationName,
            String environment,
            ApplicationSourceType publishType,
            DeployMode deployMode,
            String operatorId
    ) {
        return initialize(namespace, applicationName, environment, publishType, deployMode, RolloutStrategy.FULL, operatorId);
    }

    public static Pipeline initialize(
            String namespace,
            String applicationName,
            String environment,
            ApplicationSourceType publishType,
            DeployMode deployMode,
            RolloutStrategy rolloutStrategy,
            String operatorId
    ) {
        Pipeline pipeline = new Pipeline();
        pipeline.setNamespace(namespace);
        pipeline.setApplicationName(applicationName);
        pipeline.setEnvironment(environment);
        pipeline.setPublishType(publishType);
        pipeline.setDeployMode(deployMode != null ? deployMode : DeployMode.IMMEDIATE);
        pipeline.setRolloutStrategy(rolloutStrategy != null ? rolloutStrategy : RolloutStrategy.FULL);
        pipeline.setOperatorId(operatorId);
        pipeline.setStatus(PipelineStatus.INITIALIZED);
        pipeline.setTriggerType(PipelineTriggerType.RELEASE);
        return pipeline;
    }

    /**
     * Builds a rollback pipeline that reuses a historic pipeline's artifact (image) and skips the build phase.
     * The source must be a successfully deployed pipeline; the new pipeline starts at {@link PipelineStatus#INITIALIZED}
     * and is expected to transition directly to {@link PipelineStatus#DEPLOYING}.
     */
    public static Pipeline rollback(Pipeline source, String operatorId) {
        Pipeline pipeline = new Pipeline();
        pipeline.setNamespace(source.getNamespace());
        pipeline.setApplicationName(source.getApplicationName());
        pipeline.setEnvironment(source.getEnvironment());
        pipeline.setArtifact(source.getArtifact());
        pipeline.setPublishType(source.getPublishType());
        pipeline.setPublishConfig(source.getPublishConfig());
        pipeline.setDeployMode(DeployMode.IMMEDIATE);
        pipeline.setRolloutStrategy(RolloutStrategy.FULL);
        pipeline.setOperatorId(operatorId);
        pipeline.setStatus(PipelineStatus.INITIALIZED);
        pipeline.setTriggerType(PipelineTriggerType.ROLLBACK);
        pipeline.setRollbackFromPipelineId(source.getId());
        return pipeline;
    }

    /**
     * An image publish: the artifact is known up front and no build job runs, so the pipeline is born with
     * it and, like a rollback, goes from {@link PipelineStatus#INITIALIZED} straight to deploying (or parks in
     * {@link PipelineStatus#BUILD_SUCCEEDED} under {@link DeployMode#MANUAL}).
     */
    public static Pipeline initializeWithArtifact(
            String namespace,
            String applicationName,
            String environment,
            ImagePublishConfig publishConfig,
            DeployMode deployMode,
            String operatorId
    ) {
        return initializeWithArtifact(
                namespace, applicationName, environment, publishConfig, deployMode, RolloutStrategy.FULL, operatorId);
    }

    public static Pipeline initializeWithArtifact(
            String namespace,
            String applicationName,
            String environment,
            ImagePublishConfig publishConfig,
            DeployMode deployMode,
            RolloutStrategy rolloutStrategy,
            String operatorId
    ) {
        Pipeline pipeline = initialize(namespace, applicationName, environment,
                ApplicationSourceType.IMAGE, deployMode, rolloutStrategy, operatorId);
        pipeline.setPublishConfig(publishConfig);
        pipeline.setArtifact(publishConfig.artifact());
        return pipeline;
    }

    public RolloutStrategy effectiveRolloutStrategy() {
        return rolloutStrategy != null ? rolloutStrategy : RolloutStrategy.FULL;
    }

    public RolloutState planInitialRollout(int desiredReplicas, WorkloadBaseline baseline) {
        return RolloutState.plan(effectiveRolloutStrategy(), triggerType, desiredReplicas, baseline);
    }

    public RolloutState planRolloutAdjustment(int targetReplicas) {
        if (rolloutState == null) {
            throw new BizException("Pipeline is not in canary rollout mode");
        }
        if (status != PipelineStatus.PAUSED) {
            throw new BizException("Canary rollout can only be adjusted while PAUSED");
        }
        return rolloutState.advanceTo(targetReplicas);
    }

    public RolloutOutcome evaluateRollout(RolloutObservation observation) {
        if (observation == null) {
            return RolloutOutcome.WAIT;
        }
        if (observation.workloadMissing()) {
            return RolloutOutcome.FAIL;
        }
        boolean canaryStep = rolloutState != null && rolloutState.isCanaryStep();
        if (observation.hasFailure()) {
            return canaryStep ? RolloutOutcome.PAUSE_WITH_ERROR : RolloutOutcome.FAIL;
        }
        RolloutProgress progress = observation.progress();
        if (progress == RolloutProgress.CONVERGED) {
            return rolloutState != null && rolloutState.isAborting()
                    ? RolloutOutcome.ABORTED
                    : RolloutOutcome.SUCCEED;
        }
        if (progress == RolloutProgress.NO_CHANGE) {
            return rolloutState != null ? RolloutOutcome.SUCCEED_NO_CHANGE : RolloutOutcome.SUCCEED;
        }
        if (progress == RolloutProgress.STEP_CONVERGED && canaryStep) {
            return RolloutOutcome.PAUSE;
        }
        if (observation.timedOut()) {
            return canaryStep ? RolloutOutcome.PAUSE_WITH_ERROR : RolloutOutcome.FAIL;
        }
        return RolloutOutcome.WAIT;
    }

    public boolean isCanaryAdjustmentDeploying() {
        return status == PipelineStatus.DEPLOYING && rolloutState != null;
    }

    public boolean canUserStop() {
        return STATE_MACHINE.canUserStop(this);
    }

    public boolean canAdjustRollout() {
        return status == PipelineStatus.PAUSED && rolloutState != null;
    }

    public boolean isRolloutActive() {
        return rolloutState != null && (status == PipelineStatus.PAUSED
                || status == PipelineStatus.ROLLING_OUT
                || status == PipelineStatus.DEPLOYING);
    }

    /**
     * The build variables this pipeline's build runs with; empty when it has none or runs no build.
     * Named without a {@code get} prefix so Jackson does not treat it as a bean property during
     * entity/domain mapping.
     */
    public List<BuildVariable> buildVariables() {
        return buildConfig != null ? buildConfig.buildVariables() : List.of();
    }

    public boolean hasBuild() {
        return triggerType != PipelineTriggerType.ROLLBACK && publishType != ApplicationSourceType.IMAGE;
    }

    public String getName() {
        return String.format("%s-pipeline-%s", applicationName, getId());
    }

    public void startBuild(String artifact) {
        this.artifact = artifact;
        transitionTo(PipelineStatus.RUNNING);
    }

    /** MANUAL-mode image publish: nothing to build, park where a built pipeline waits for its deploy. */
    public void markReadyToDeploy() {
        transitionTo(PipelineStatus.BUILD_SUCCEEDED);
    }

    public void markBuildSucceeded() {
        transitionTo(PipelineStatus.BUILD_SUCCEEDED);
    }

    public void markDeploying() {
        transitionTo(PipelineStatus.DEPLOYING);
    }

    /**
     * Enters the Kubernetes rollout phase. The artifact has been applied to the cluster but the workload may
     * not yet be ready.
     */
    public void markRollingOut() {
        transitionTo(PipelineStatus.ROLLING_OUT);
    }

    /**
     * Completes the initial deploy phase into {@link PipelineStatus#ROLLING_OUT}, recording the active
     * {@code rolloutState} (or {@code null} when running a full rollout) without mutating the user's
     * requested {@code rolloutStrategy}.
     */
    public void completeDeploy(RolloutState rolloutState) {
        this.rolloutState = rolloutState;
        this.message = null;
        transitionTo(PipelineStatus.ROLLING_OUT);
    }

    /**
     * Records the next canary step (scale forward or abort) after the cluster update succeeds and re-enters
     * {@link PipelineStatus#ROLLING_OUT}.
     */
    public void startRolloutStep(RolloutState nextState) {
        this.rolloutState = nextState;
        this.message = null;
        transitionTo(PipelineStatus.ROLLING_OUT);
    }

    public void markPaused(String message) {
        this.message = message;
        transitionTo(PipelineStatus.PAUSED);
    }

    public void markSucceeded() {
        transitionTo(PipelineStatus.SUCCEEDED);
    }

    public void completeNoChangeRollout() {
        this.rolloutState = null;
        this.message = null;
        transitionTo(PipelineStatus.SUCCEEDED);
    }

    public void markFailed(String message) {
        this.message = message;
        transitionTo(PipelineStatus.ERROR);
    }

    public void stop() {
        STATE_MACHINE.ensureCanUserStop(this);
        transitionTo(PipelineStatus.STOPPED);
    }

    public void markAborted(String message) {
        STATE_MACHINE.ensureCanCompleteAbort(status, rolloutState);
        this.message = message;
        transitionTo(PipelineStatus.STOPPED);
    }

    public boolean finished() {
        return status == PipelineStatus.SUCCEEDED
                || status == PipelineStatus.ERROR
                || status == PipelineStatus.STOPPED
                || status == PipelineStatus.BUILD_SUCCEEDED;
    }

    private void transitionTo(PipelineStatus target) {
        STATE_MACHINE.ensureCanTransition(status, target);
        this.status = target;
        if (STATE_MACHINE.isTerminal(target) && this.finishedTime == null) {
            this.finishedTime = LocalDateTime.now();
        }
    }
}
