package com.github.wellch4n.oops.application.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.DeploymentHealth;
import com.github.wellch4n.oops.application.dto.PipelineDto;
import com.github.wellch4n.oops.application.event.PipelineNotificationEvent;
import com.github.wellch4n.oops.application.event.PipelineNotificationType;
import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.ArtifactDeploymentExecutor;
import com.github.wellch4n.oops.application.port.PipelineJobGateway;
import com.github.wellch4n.oops.application.port.PipelineLogStreamGateway;
import com.github.wellch4n.oops.application.port.repository.ApplicationRepository;
import com.github.wellch4n.oops.application.port.repository.PipelineRepository;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationAccessPolicy;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.delivery.DeploymentConcurrencyPolicy;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.PipelineStateMachine;
import com.github.wellch4n.oops.domain.delivery.RolloutObservation;
import com.github.wellch4n.oops.domain.delivery.RolloutOutcome;
import com.github.wellch4n.oops.domain.delivery.RolloutProgress;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.delivery.WorkloadBaseline;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.shared.Operator;
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.PipelineTriggerType;
import com.github.wellch4n.oops.domain.shared.RolloutStrategy;
import com.github.wellch4n.oops.domain.shared.UserRole;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesRollouts;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.RolloutUnsticker;
import com.github.wellch4n.oops.infrastructure.lock.NamedLockRegistry;
import com.github.wellch4n.oops.infrastructure.scheduler.PipelineInstanceScanJob;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.context.ApplicationEventPublisher;

class CanaryRolloutTests {

    private static final String NAMESPACE = "default";
    private static final String APP_NAME = "demo";
    private static final String ENV = "prod";
    private static final String PIPELINE_ID = "canary-pipeline-1";
    private static final String OPERATOR = "operator-1";

    private PipelineRepository pipelineRepository;
    private ApplicationRuntimeGateway runtimeGateway;
    private ArtifactDeploymentExecutor deploymentExecutor;
    private ApplicationEventPublisher eventPublisher;
    private NamedLockRegistry lockRegistry;
    private ArtifactDeployRunner deployRunner;
    private PipelineService pipelineService;
    private PipelineInstanceScanJob scanJob;
    private Application application;

    @BeforeEach
    void setUp() {
        pipelineRepository = mock(PipelineRepository.class);
        ApplicationRepository applicationRepository = mock(ApplicationRepository.class);
        EnvironmentService environmentService = mock(EnvironmentService.class);
        runtimeGateway = mock(ApplicationRuntimeGateway.class);
        deploymentExecutor = mock(ArtifactDeploymentExecutor.class);
        eventPublisher = mock(ApplicationEventPublisher.class);
        lockRegistry = mock(NamedLockRegistry.class);
        UserService userService = mock(UserService.class);

        deployRunner = new ArtifactDeployRunner(
                pipelineRepository,
                environmentService,
                eventPublisher,
                deploymentExecutor,
                runtimeGateway,
                PipelineStateMachine.getInstance()
        );

        pipelineService = new PipelineService(
                pipelineRepository,
                environmentService,
                applicationRepository,
                userService,
                eventPublisher,
                deployRunner,
                mock(PipelineJobGateway.class),
                mock(PipelineLogStreamGateway.class),
                PipelineStateMachine.getInstance(),
                new DeploymentConcurrencyPolicy(),
                new ApplicationAccessPolicy(),
                runtimeGateway
        );

        scanJob = new PipelineInstanceScanJob(
                applicationRepository,
                pipelineRepository,
                environmentService,
                eventPublisher,
                mock(PipelineJobGateway.class),
                deployRunner,
                PipelineStateMachine.getInstance(),
                runtimeGateway,
                lockRegistry
        );

        Environment environment = new Environment();
        environment.setName(ENV);
        when(environmentService.getEnvironment(ENV)).thenReturn(environment);

        application = new Application();
        application.setName(APP_NAME);
        application.setNamespace(NAMESPACE);
        application.setOwner(OPERATOR);
        ApplicationRuntimeSpec spec = new ApplicationRuntimeSpec();
        ApplicationRuntimeSpec.EnvironmentConfig envCfg = new ApplicationRuntimeSpec.EnvironmentConfig();
        envCfg.setEnvironment(ENV);
        envCfg.setReplicas(4);
        spec.setEnvironmentConfigs(List.of(envCfg));
        application.setRuntimeSpec(spec);

        when(applicationRepository.findAggregate(NAMESPACE, APP_NAME)).thenReturn(application);
        when(applicationRepository.findByNamespaceInAndNameIn(any(), any())).thenReturn(List.of(application));
        when(userService.findOperatorById(OPERATOR)).thenReturn(new Operator(OPERATOR, UserRole.USER, true));
        when(userService.findById(OPERATOR)).thenReturn(Optional.empty());

        when(pipelineRepository.findAllByStatus(PipelineStatus.RUNNING)).thenReturn(List.of());
        when(lockRegistry.tryAcquire(any())).thenReturn(true);
        when(lockRegistry.heldLocks()).thenReturn(Set.of());
    }

    private Pipeline canaryPipeline(PipelineStatus status, int totalReplicas, int targetReplicas) {
        Pipeline pipeline = new Pipeline();
        pipeline.setId(PIPELINE_ID);
        pipeline.setNamespace(NAMESPACE);
        pipeline.setApplicationName(APP_NAME);
        pipeline.setEnvironment(ENV);
        pipeline.setArtifact("registry.example.com/demo:v2");
        pipeline.setOperatorId(OPERATOR);
        pipeline.setRolloutStrategy(RolloutStrategy.CANARY);
        pipeline.setRolloutState(new RolloutState(totalReplicas, targetReplicas, "demo-rev-v1", "registry.example.com/demo:v1"));
        pipeline.setStatus(status);
        when(pipelineRepository.findByNamespaceAndApplicationNameAndId(NAMESPACE, APP_NAME, PIPELINE_ID)).thenReturn(pipeline);
        return pipeline;
    }

    @Test
    void scaleForwardFromPausedAppliesNextStepAndEntersRollingOut() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.PAUSED, 4, 1);
        when(pipelineRepository.updateStatusIfMatchAndRolloutState(
                PIPELINE_ID, PipelineStatus.PAUSED, pipeline.getRolloutState(), PipelineStatus.DEPLOYING)).thenReturn(1);
        when(pipelineRepository.updateStatusAndRolloutIfMatch(
                eq(PIPELINE_ID), eq(PipelineStatus.DEPLOYING), eq(PipelineStatus.ROLLING_OUT),
                any(), isNull())).thenReturn(1);

        PipelineDto result = pipelineService.adjustRollout(NAMESPACE, APP_NAME, PIPELINE_ID, 3, OPERATOR);

        assertEquals(PipelineStatus.ROLLING_OUT, result.status());
        assertEquals(3, result.rolloutState().targetReplicas());
        assertFalse(result.canStop());
        assertFalse(result.canAdjustRollout());
        assertTrue(result.rolloutActive());
        verify(runtimeGateway).applyRolloutStep(
                any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID),
                eq(new RolloutState(4, 3, "demo-rev-v1", "registry.example.com/demo:v1")));
    }

    @Test
    void rejectsIntermediateScaleBackAndRollingOutAdjustment() {
        canaryPipeline(PipelineStatus.PAUSED, 4, 3);
        assertThrows(BizException.class, () -> pipelineService.adjustRollout(NAMESPACE, APP_NAME, PIPELINE_ID, 1, OPERATOR));

        canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 1);
        assertThrows(BizException.class, () -> pipelineService.adjustRollout(NAMESPACE, APP_NAME, PIPELINE_ID, 0, OPERATOR));

        verify(runtimeGateway, never()).applyRolloutStep(any(), any(), any(), any(), any());
    }

    @Test
    void dragToZeroFromPausedAppliesAbortingStep() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.PAUSED, 4, 2);
        when(pipelineRepository.updateStatusIfMatchAndRolloutState(
                PIPELINE_ID, PipelineStatus.PAUSED, pipeline.getRolloutState(), PipelineStatus.DEPLOYING)).thenReturn(1);
        when(pipelineRepository.updateStatusAndRolloutIfMatch(
                eq(PIPELINE_ID), eq(PipelineStatus.DEPLOYING), eq(PipelineStatus.ROLLING_OUT),
                any(), isNull())).thenReturn(1);

        PipelineDto result = pipelineService.adjustRollout(NAMESPACE, APP_NAME, PIPELINE_ID, 0, OPERATOR);

        assertEquals(PipelineStatus.ROLLING_OUT, result.status());
        assertTrue(result.rolloutState().isAborting());
        verify(runtimeGateway).applyRolloutStep(
                any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID),
                eq(new RolloutState(4, 0, "demo-rev-v1", "registry.example.com/demo:v1")));
    }

    @Test
    void k8sFailureRestoresPausedStatus() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.PAUSED, 4, 1);
        when(pipelineRepository.updateStatusIfMatchAndRolloutState(
                PIPELINE_ID, PipelineStatus.PAUSED, pipeline.getRolloutState(), PipelineStatus.DEPLOYING)).thenReturn(1);
        doThrow(new RuntimeException("apiserver timeout"))
                .when(runtimeGateway).applyRolloutStep(any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID), any());

        assertThrows(BizException.class, () -> pipelineService.adjustRollout(NAMESPACE, APP_NAME, PIPELINE_ID, 2, OPERATOR));

        verify(pipelineRepository).updateStatusAndMessageIfMatch(PIPELINE_ID, PipelineStatus.DEPLOYING, PipelineStatus.PAUSED, null);
    }

    @Test
    void stopPipelineIsRejectedDuringInitialAndAdjustmentCanaryDeploying() {
        canaryPipeline(PipelineStatus.DEPLOYING, 4, 1);
        assertThrows(BizException.class, () -> pipelineService.stopPipeline(NAMESPACE, APP_NAME, PIPELINE_ID, OPERATOR));

        Pipeline initialCanary = canaryPipeline(PipelineStatus.DEPLOYING, 4, 1);
        initialCanary.setRolloutState(null);
        assertThrows(BizException.class, () -> pipelineService.stopPipeline(NAMESPACE, APP_NAME, PIPELINE_ID, OPERATOR));
    }

    @Test
    void deployRunnerPlansCanaryFromBaselineAndRevertsBaselineOnFailure() {
        Pipeline pipeline = new Pipeline();
        pipeline.setId(PIPELINE_ID);
        pipeline.setNamespace(NAMESPACE);
        pipeline.setApplicationName(APP_NAME);
        pipeline.setEnvironment(ENV);
        pipeline.setStatus(PipelineStatus.BUILD_SUCCEEDED);
        pipeline.setRolloutStrategy(RolloutStrategy.CANARY);
        pipeline.setTriggerType(PipelineTriggerType.RELEASE);

        when(pipelineRepository.updateStatusIfMatch(PIPELINE_ID, PipelineStatus.BUILD_SUCCEEDED, PipelineStatus.DEPLOYING))
                .thenReturn(1);
        when(runtimeGateway.getWorkloadBaseline(any(), eq(NAMESPACE), eq(APP_NAME)))
                .thenReturn(new WorkloadBaseline(4, 4, "demo-rev-v1", "demo-rev-v1", "registry.example.com/demo:v1"));
        doThrow(new RuntimeException("ingress failed"))
                .when(deploymentExecutor).deploy(any(), any(), any(), any(), any(), any(), any(), any());
        when(pipelineRepository.updateStatusAndMessageIfMatch(
                eq(PIPELINE_ID), eq(PipelineStatus.DEPLOYING), eq(PipelineStatus.ERROR), any())).thenReturn(1);

        assertThrows(BizException.class, () -> deployRunner.run(
                pipeline, application, PipelineStatus.BUILD_SUCCEEDED,
                new ArtifactDeployRunner.Messages("deploying", "rolling", "failed", "Deploy failed: ")));

        verify(runtimeGateway).applyRolloutStep(
                any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID),
                eq(new RolloutState(4, 0, "demo-rev-v1", "registry.example.com/demo:v1")));
    }

    @Test
    void deployRunnerPreservesRequestedStrategyAndNotifiesOnCanaryDegradation() {
        Pipeline pipeline = new Pipeline();
        pipeline.setId(PIPELINE_ID);
        pipeline.setNamespace(NAMESPACE);
        pipeline.setApplicationName(APP_NAME);
        pipeline.setEnvironment(ENV);
        pipeline.setStatus(PipelineStatus.BUILD_SUCCEEDED);
        pipeline.setRolloutStrategy(RolloutStrategy.CANARY);
        pipeline.setTriggerType(PipelineTriggerType.RELEASE);

        when(pipelineRepository.updateStatusIfMatch(PIPELINE_ID, PipelineStatus.BUILD_SUCCEEDED, PipelineStatus.DEPLOYING))
                .thenReturn(1);
        // Unhealthy baseline (only 3/4 ready) degrades to full rollout
        when(runtimeGateway.getWorkloadBaseline(any(), eq(NAMESPACE), eq(APP_NAME)))
                .thenReturn(new WorkloadBaseline(4, 3, "demo-rev-v1", "demo-rev-v1", "registry.example.com/demo:v1"));
        when(pipelineRepository.updateStatusIfMatch(PIPELINE_ID, PipelineStatus.DEPLOYING, PipelineStatus.ROLLING_OUT))
                .thenReturn(1);

        deployRunner.run(pipeline, application, PipelineStatus.BUILD_SUCCEEDED,
                new ArtifactDeployRunner.Messages("deploying", "正在等待新版本发布生效…", "failed", "Deploy failed: "));

        // Strategy stays CANARY; rolloutState is null to reflect actual full rollout
        assertEquals(RolloutStrategy.CANARY, pipeline.getRolloutStrategy());
        assertNull(pipeline.getRolloutState());
        verify(deploymentExecutor).deploy(eq(pipeline), eq(application), any(), any(), any(), any(), any(), isNull());

        ArgumentCaptor<Object> captor = ArgumentCaptor.forClass(Object.class);
        verify(eventPublisher, org.mockito.Mockito.atLeastOnce()).publishEvent(captor.capture());
        PipelineNotificationEvent rollingEvent = captor.getAllValues().stream()
                .filter(PipelineNotificationEvent.class::isInstance)
                .map(PipelineNotificationEvent.class::cast)
                .filter(e -> e.type() == PipelineNotificationType.ROLLING_OUT)
                .findFirst().orElseThrow();
        assertTrue(rollingEvent.detail().contains("自动转为全量发布"));
    }

    @Test
    void scanJobPausesCanaryStepAndReleasesLock() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 1);
        when(pipelineRepository.findByStatusIn(anyList())).thenReturn(List.of(pipeline));
        when(runtimeGateway.getDeploymentHealth(any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID), eq(pipeline.getRolloutState())))
                .thenReturn(new DeploymentHealth(false, RolloutProgress.STEP_CONVERGED, 4, 4, null, null));
        when(pipelineRepository.updateStatusAndMessageIfMatch(PIPELINE_ID, PipelineStatus.ROLLING_OUT, PipelineStatus.PAUSED, null))
                .thenReturn(1);

        scanJob.scanRollingOutPipelines();

        verify(pipelineRepository).updateStatusAndMessageIfMatch(PIPELINE_ID, PipelineStatus.ROLLING_OUT, PipelineStatus.PAUSED, null);
        verify(lockRegistry).release("oops:pipeline:" + PIPELINE_ID);
        ArgumentCaptor<Object> captor = ArgumentCaptor.forClass(Object.class);
        verify(eventPublisher).publishEvent(captor.capture());
        assertEquals(PipelineNotificationType.ROLLOUT_PAUSED, ((PipelineNotificationEvent) captor.getValue()).type());
    }

    @Test
    void canaryFailureParksInPausedWithErrorMessage() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 1);
        when(pipelineRepository.findByStatusIn(anyList())).thenReturn(List.of(pipeline));
        when(runtimeGateway.getDeploymentHealth(any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID), eq(pipeline.getRolloutState())))
                .thenReturn(new DeploymentHealth(false, RolloutProgress.IN_PROGRESS, 4, 3, "ImagePullBackOff (demo-3)", Instant.now()));
        when(pipelineRepository.updateStatusAndMessageIfMatch(eq(PIPELINE_ID), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.PAUSED), any()))
                .thenReturn(1);

        scanJob.scanRollingOutPipelines();

        verify(pipelineRepository).updateStatusAndMessageIfMatch(eq(PIPELINE_ID), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.PAUSED), any());
        verify(lockRegistry).release("oops:pipeline:" + PIPELINE_ID);
    }

    @Test
    void sameTemplateCanaryResetsPartitionAndSucceedsPreservingStrategy() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 1);
        when(pipelineRepository.findByStatusIn(anyList())).thenReturn(List.of(pipeline));
        when(runtimeGateway.getDeploymentHealth(any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID), eq(pipeline.getRolloutState())))
                .thenReturn(new DeploymentHealth(false, RolloutProgress.NO_CHANGE, 4, 4, null, null));
        when(pipelineRepository.updateStatusAndRolloutIfMatch(
                PIPELINE_ID, PipelineStatus.ROLLING_OUT, PipelineStatus.SUCCEEDED, null, null))
                .thenReturn(1);

        scanJob.scanRollingOutPipelines();

        verify(runtimeGateway).applyRolloutStep(
                any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID),
                eq(new RolloutState(4, 4, "demo-rev-v1", "registry.example.com/demo:v1")));
        verify(pipelineRepository).updateStatusAndRolloutIfMatch(
                PIPELINE_ID, PipelineStatus.ROLLING_OUT, PipelineStatus.SUCCEEDED, null, null);
        assertEquals(RolloutStrategy.CANARY, pipeline.getRolloutStrategy());
        assertNull(pipeline.getRolloutState());
    }

    @Test
    void scanJobCompletesAbortToStopped() {
        Pipeline pipeline = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 0);
        when(pipelineRepository.findByStatusIn(anyList())).thenReturn(List.of(pipeline));
        when(runtimeGateway.getDeploymentHealth(any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID), eq(pipeline.getRolloutState())))
                .thenReturn(new DeploymentHealth(false, RolloutProgress.CONVERGED, 4, 4, null, null));
        when(pipelineRepository.updateStatusAndMessageIfMatch(eq(PIPELINE_ID), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.STOPPED), any()))
                .thenReturn(1);

        scanJob.scanRollingOutPipelines();

        verify(pipelineRepository).updateStatusAndMessageIfMatch(eq(PIPELINE_ID), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.STOPPED), any());
        verify(lockRegistry).release("oops:pipeline:" + PIPELINE_ID);
    }

    @Test
    void scanJobReReadsFreshRolloutStateAfterAcquiringLock() {
        // Stale list snapshot still had target=1, while DB already transitioned to aborting (target=0)
        Pipeline stale = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 1);
        Pipeline freshAborting = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 0);
        when(pipelineRepository.findByStatusIn(anyList())).thenReturn(List.of(stale));
        when(pipelineRepository.findByNamespaceAndApplicationNameAndId(NAMESPACE, APP_NAME, PIPELINE_ID))
                .thenReturn(freshAborting);
        when(runtimeGateway.getDeploymentHealth(any(), eq(NAMESPACE), eq(APP_NAME), eq(PIPELINE_ID), eq(freshAborting.getRolloutState())))
                .thenReturn(new DeploymentHealth(false, RolloutProgress.CONVERGED, 4, 4, null, null));
        when(pipelineRepository.updateStatusAndMessageIfMatch(eq(PIPELINE_ID), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.STOPPED), any()))
                .thenReturn(1);

        scanJob.scanRollingOutPipelines();

        verify(pipelineRepository).updateStatusAndMessageIfMatch(eq(PIPELINE_ID), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.STOPPED), any());
        verify(pipelineRepository, never()).updateStatusIfMatch(eq(PIPELINE_ID), any(), eq(PipelineStatus.SUCCEEDED));
    }

    @Test
    void adjustRolloutRejectsStaleRolloutStateAba() {
        Pipeline paused = canaryPipeline(PipelineStatus.PAUSED, 4, 1);
        when(pipelineRepository.updateStatusIfMatchAndRolloutState(
                PIPELINE_ID, PipelineStatus.PAUSED, paused.getRolloutState(), PipelineStatus.DEPLOYING)).thenReturn(0);
        assertThrows(BizException.class, () -> pipelineService.adjustRollout(NAMESPACE, APP_NAME, PIPELINE_ID, 2, OPERATOR));
        verify(runtimeGateway, never()).applyRolloutStep(any(), any(), any(), any(), any());
    }

    @Test
    void domainPlanningDecisionTableAndKubernetesPartitionMapping() {
        WorkloadBaseline healthy = new WorkloadBaseline(4, 4, "rev-1", "rev-1", "img:v1");
        RolloutState planned = RolloutState.plan(RolloutStrategy.CANARY, PipelineTriggerType.RELEASE, 4, healthy);
        assertEquals(new RolloutState(4, 1, "rev-1", "img:v1"), planned);
        assertNull(RolloutState.plan(RolloutStrategy.FULL, PipelineTriggerType.RELEASE, 4, healthy));
        assertNull(RolloutState.plan(RolloutStrategy.CANARY, PipelineTriggerType.ROLLBACK, 4, healthy));
        assertNull(RolloutState.plan(RolloutStrategy.CANARY, PipelineTriggerType.RELEASE, 1, healthy));
        assertNull(RolloutState.plan(RolloutStrategy.CANARY, PipelineTriggerType.RELEASE, 4,
                new WorkloadBaseline(4, 3, "rev-1", "rev-1", "img:v1")));

        assertEquals(3, KubernetesRollouts.partitionOf(planned));
        assertEquals(0, KubernetesRollouts.partitionOf(planned.advanceTo(4)));
        assertEquals(0, KubernetesRollouts.partitionOf(planned.advanceTo(0)));
        assertThrows(BizException.class, () -> planned.advanceTo(3).advanceTo(2));
        assertThrows(BizException.class, () -> planned.advanceTo(5));

        Pipeline canary = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 1);
        assertEquals(RolloutOutcome.PAUSE, canary.evaluateRollout(new RolloutObservation(false, RolloutProgress.STEP_CONVERGED, null, false)));
        assertEquals(RolloutOutcome.PAUSE_WITH_ERROR, canary.evaluateRollout(new RolloutObservation(false, RolloutProgress.IN_PROGRESS, "CrashLoopBackOff", false)));
        assertEquals(RolloutOutcome.PAUSE_WITH_ERROR, canary.evaluateRollout(new RolloutObservation(false, RolloutProgress.IN_PROGRESS, null, true)));
        assertEquals(RolloutOutcome.SUCCEED_NO_CHANGE, canary.evaluateRollout(new RolloutObservation(false, RolloutProgress.NO_CHANGE, null, false)));
        assertEquals(RolloutOutcome.FAIL, canary.evaluateRollout(new RolloutObservation(true, RolloutProgress.IN_PROGRESS, null, false)));

        Pipeline aborting = canaryPipeline(PipelineStatus.ROLLING_OUT, 4, 0);
        assertEquals(RolloutOutcome.ABORTED, aborting.evaluateRollout(new RolloutObservation(false, RolloutProgress.CONVERGED, null, false)));
        assertEquals(RolloutOutcome.FAIL, aborting.evaluateRollout(new RolloutObservation(false, RolloutProgress.IN_PROGRESS, "ErrImagePull", false)));

        assertEquals(3, RolloutUnsticker.parsePodOrdinal("my-app-3"));
        assertEquals(-1, RolloutUnsticker.parsePodOrdinal("invalid"));
    }
}
