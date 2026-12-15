package com.github.wellch4n.oops.application.service;

import com.github.wellch4n.oops.application.event.PipelineNotificationEvent;
import com.github.wellch4n.oops.application.event.PipelineNotificationType;
import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.ArtifactDeploymentExecutor;
import com.github.wellch4n.oops.application.port.repository.PipelineRepository;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.application.ApplicationServiceConfig;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.PipelineStateMachine;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.delivery.WorkloadBaseline;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.PipelineTriggerType;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.shared.exception.BizException;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.context.ApplicationEventPublisher;
import org.springframework.stereotype.Component;

/**
 * Drives a pipeline whose artifact already exists through the deploy phase: claims it into DEPLOYING with
 * a conditional update, plans any canary rollout from the live baseline, applies the artifact to the cluster,
 * and hands it to the rollout scan as ROLLING_OUT. Shared by manual deploy, rollback, image publish, and
 * immediate post-build deploy.
 */
@Slf4j
@Component
public class ArtifactDeployRunner {

    /** The notification texts one caller uses; {@code failurePrefix} heads the exception thrown on failure. */
    public record Messages(String deploying, String rollingOut, String failedFallback, String failurePrefix) {
    }

    private final PipelineRepository pipelineRepository;
    private final EnvironmentService environmentService;
    private final ApplicationEventPublisher eventPublisher;
    private final ArtifactDeploymentExecutor artifactDeploymentExecutor;
    private final ApplicationRuntimeGateway applicationRuntimeGateway;
    private final PipelineStateMachine pipelineStateMachine;

    public ArtifactDeployRunner(PipelineRepository pipelineRepository,
                                EnvironmentService environmentService,
                                ApplicationEventPublisher eventPublisher,
                                ArtifactDeploymentExecutor artifactDeploymentExecutor,
                                ApplicationRuntimeGateway applicationRuntimeGateway,
                                PipelineStateMachine pipelineStateMachine) {
        this.pipelineRepository = pipelineRepository;
        this.environmentService = environmentService;
        this.eventPublisher = eventPublisher;
        this.artifactDeploymentExecutor = artifactDeploymentExecutor;
        this.applicationRuntimeGateway = applicationRuntimeGateway;
        this.pipelineStateMachine = pipelineStateMachine;
    }

    /**
     * Moves {@code pipeline} from {@code from} through DEPLOYING into ROLLING_OUT. Throws {@link BizException}
     * when the claim is lost or the deploy fails; in the latter case the pipeline has already been marked ERROR.
     */
    public void run(Pipeline pipeline, Application application, PipelineStatus from, Messages messages) {
        pipelineStateMachine.ensureCanTransition(from, PipelineStatus.DEPLOYING);
        int claimed = pipelineRepository.updateStatusIfMatch(pipeline.getId(), from, PipelineStatus.DEPLOYING);
        if (claimed == 0) {
            throw new BizException("Pipeline state changed concurrently, please retry");
        }
        pipeline.markDeploying();
        eventPublisher.publishEvent(PipelineNotificationEvent.of(
                pipeline, PipelineNotificationType.DEPLOYING, messages.deploying()
        ));

        Environment environment = null;
        RolloutState rolloutState = null;
        try {
            environment = requireEnvironment(pipeline.getEnvironment());
            ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec =
                    application.runtimeEnvironmentConfigOrDefault(pipeline.getEnvironment());
            ApplicationRuntimeSpec.HealthCheck healthCheck = application.healthCheckOrDefault();
            ApplicationServiceConfig serviceConfig = application.serviceConfigOrDefault();
            ApplicationExpertConfig.EnvironmentConfig expertConfig =
                    application.expertEnvironmentConfigOrDefault(pipeline.getEnvironment());

            rolloutState = planInitialRollout(pipeline, environment, runtimeSpec);
            artifactDeploymentExecutor.deploy(
                    pipeline, application, environment, runtimeSpec, healthCheck, serviceConfig, expertConfig, rolloutState);

            completeDeployPhase(pipeline, rolloutState, messages.rollingOut());
        } catch (Exception exception) {
            if (rolloutState != null && environment != null) {
                revertCanaryBaselineBestEffort(environment, pipeline, rolloutState);
            }
            pipelineStateMachine.ensureCanTransition(PipelineStatus.DEPLOYING, PipelineStatus.ERROR);
            String message = StringUtils.defaultIfBlank(exception.getMessage(), messages.failedFallback());
            int failed = pipelineRepository.updateStatusAndMessageIfMatch(
                    pipeline.getId(), PipelineStatus.DEPLOYING, PipelineStatus.ERROR, message);
            if (failed > 0) {
                pipeline.markFailed(message);
                eventPublisher.publishEvent(PipelineNotificationEvent.of(
                        pipeline, PipelineNotificationType.FAILED, message
                ));
            }
            throw new BizException(messages.failurePrefix() + exception.getMessage(), exception);
        }
    }

    private RolloutState planInitialRollout(Pipeline pipeline,
                                            Environment environment,
                                            ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec) {
        int desiredReplicas = runtimeSpec.getReplicas() == null ? 0 : runtimeSpec.getReplicas();
        if (pipeline.effectiveRolloutStrategy() != RolloutStrategy.CANARY
                || pipeline.getTriggerType() == PipelineTriggerType.ROLLBACK
                || desiredReplicas <= 1) {
            return null;
        }
        WorkloadBaseline baseline = applicationRuntimeGateway.getWorkloadBaseline(
                environment, pipeline.getNamespace(), pipeline.getApplicationName());
        return pipeline.planInitialRollout(desiredReplicas, baseline);
    }

    private void completeDeployPhase(Pipeline pipeline, RolloutState rolloutState, String rollingOutDetail) {
        pipelineStateMachine.ensureCanTransition(PipelineStatus.DEPLOYING, PipelineStatus.ROLLING_OUT);
        int updated = rolloutState != null
                ? pipelineRepository.updateStatusAndRolloutIfMatch(
                        pipeline.getId(), PipelineStatus.DEPLOYING, PipelineStatus.ROLLING_OUT, rolloutState, null)
                : pipelineRepository.updateStatusIfMatch(
                        pipeline.getId(), PipelineStatus.DEPLOYING, PipelineStatus.ROLLING_OUT);
        if (updated == 0) {
            log.info("Pipeline {} left DEPLOYING while its artifact was applied; not entering rollout", pipeline.getId());
            return;
        }
        pipeline.completeDeploy(rolloutState);
        String detail = pipeline.effectiveRolloutStrategy() == RolloutStrategy.CANARY && rolloutState == null
                ? rollingOutDetail + "（当前基线不满足灰度条件，已自动转为全量发布）"
                : rollingOutDetail;
        eventPublisher.publishEvent(PipelineNotificationEvent.of(
                pipeline, PipelineNotificationType.ROLLING_OUT, detail
        ));
    }

    private void revertCanaryBaselineBestEffort(Environment environment, Pipeline pipeline, RolloutState rolloutState) {
        try {
            // Restore the baseline template before resetting partition to 0 — clearing partition alone
            // after StatefulSetProcessor wrote the new template would promote the failed release to all pods.
            applicationRuntimeGateway.applyRolloutStep(
                    environment, pipeline.getNamespace(), pipeline.getApplicationName(),
                    pipeline.getId(), rolloutState.advanceTo(0));
        } catch (Exception cleanupException) {
            log.warn("Failed to revert canary baseline after deploy error for pipeline {}: {}",
                    pipeline.getId(), cleanupException.getMessage());
        }
    }

    private Environment requireEnvironment(String environmentName) {
        Environment environment = environmentService.getEnvironment(environmentName);
        if (environment == null) {
            throw new BizException("Environment not found: " + environmentName);
        }
        return environment;
    }
}
