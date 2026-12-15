package com.github.wellch4n.oops.application.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyList;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.DeployCommand;
import com.github.wellch4n.oops.application.dto.GitDeployStrategyParam;
import com.github.wellch4n.oops.application.event.PipelineNotificationEvent;
import com.github.wellch4n.oops.application.event.PipelineNotificationType;
import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.ArtifactDeploymentExecutor;
import com.github.wellch4n.oops.application.port.PipelineBuildExecutor;
import com.github.wellch4n.oops.application.port.PipelineBuildSubmission;
import com.github.wellch4n.oops.application.port.repository.ApplicationRepository;
import com.github.wellch4n.oops.application.port.repository.PipelineRepository;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationAccessPolicy;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfigPolicy;
import com.github.wellch4n.oops.domain.application.GitSourceConfig;
import com.github.wellch4n.oops.domain.delivery.DeployStrategyPolicy;
import com.github.wellch4n.oops.domain.delivery.DeploymentConcurrencyPolicy;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.delivery.PipelineStateMachine;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.DeployMode;
import com.github.wellch4n.oops.domain.shared.Operator;
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.domain.shared.UserRole;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.mockito.InOrder;
import org.springframework.context.ApplicationEventPublisher;

class DeploymentServiceBuildSubmitTests {

    private static final String NAMESPACE = "default";
    private static final String APP_NAME = "demo";
    private static final String ENV = "prod";
    private static final String NEW_ID = "new-pipeline-id";
    private static final String OPERATOR = "operator-1";

    private PipelineRepository pipelineRepository;
    private PipelineBuildExecutor pipelineBuildExecutor;
    private ApplicationEventPublisher eventPublisher;
    private DeploymentService deploymentService;

    @BeforeEach
    void setUp() {
        pipelineRepository = mock(PipelineRepository.class);
        pipelineBuildExecutor = mock(PipelineBuildExecutor.class);
        eventPublisher = mock(ApplicationEventPublisher.class);
        ApplicationRepository applicationRepository = mock(ApplicationRepository.class);
        EnvironmentService environmentService = mock(EnvironmentService.class);
        UserService userService = mock(UserService.class);
        ArtifactDeploymentExecutor artifactDeploymentExecutor = mock(ArtifactDeploymentExecutor.class);

        deploymentService = new DeploymentService(
                applicationRepository,
                pipelineRepository,
                environmentService,
                pipelineBuildExecutor,
                eventPublisher,
                new DeployStrategyPolicy(),
                new DeploymentConcurrencyPolicy(),
                new ApplicationAccessPolicy(),
                userService,
                new ArtifactDeployRunner(pipelineRepository, environmentService, eventPublisher,
                        artifactDeploymentExecutor, mock(ApplicationRuntimeGateway.class), PipelineStateMachine.getInstance()));

        Application application = new Application();
        application.setName(APP_NAME);
        application.setNamespace(NAMESPACE);
        application.setOwner(OPERATOR);
        ApplicationBuildConfig buildConfig = new ApplicationBuildConfig();
        buildConfig.setSourceType(ApplicationSourceType.GIT);
        buildConfig.setSourceConfig(new GitSourceConfig("https://github.com/org/demo.git"));
        application.updateBuildConfig(buildConfig, new ApplicationBuildConfigPolicy());
        when(applicationRepository.findAggregate(NAMESPACE, APP_NAME)).thenReturn(application);
        when(userService.findOperatorById(OPERATOR)).thenReturn(new Operator(OPERATOR, UserRole.USER, true));

        Environment environment = new Environment();
        environment.setName(ENV);
        when(environmentService.getEnvironment(ENV)).thenReturn(environment);

        when(pipelineRepository.save(any(Pipeline.class))).thenAnswer(invocation -> {
            Pipeline saved = invocation.getArgument(0);
            if (saved.getId() == null) {
                saved.setId(NEW_ID);
            }
            return saved;
        });
        when(pipelineRepository.existsByNamespaceAndApplicationNameAndStatusIn(eq(NAMESPACE), eq(APP_NAME), anyList()))
                .thenReturn(false);
    }

    @Test
    void marksPipelineFailedAndSkipsCreatedNotificationWhenBuildSubmitThrows() {
        when(pipelineBuildExecutor.submit(any(), any(), any(), any()))
                .thenThrow(new IllegalStateException("Failed to submit pipeline build job: invalid cache repo"));
        when(pipelineRepository.updateStatusAndMessageIfMatch(
                eq(NEW_ID), eq(PipelineStatus.INITIALIZED), eq(PipelineStatus.ERROR), any()))
                .thenReturn(1);

        assertThrows(IllegalStateException.class, () -> deploymentService.deployApplication(
                NAMESPACE, APP_NAME,
                new DeployCommand(ENV, DeployMode.IMMEDIATE, new GitDeployStrategyParam("main")), OPERATOR));

        verify(pipelineRepository).updateStatusAndMessageIfMatch(
                NEW_ID, PipelineStatus.INITIALIZED, PipelineStatus.ERROR,
                "Failed to submit pipeline build job: invalid cache repo");
        verify(eventPublisher, never()).publishEvent(any());
    }

    @Test
    void publishesCreatedNotificationAfterBuildSubmissionSucceeds() {
        when(pipelineBuildExecutor.submit(any(), any(), any(), any()))
                .thenReturn(new PipelineBuildSubmission(NEW_ID, "registry.example.com/team/demo:" + NEW_ID));

        String pipelineId = deploymentService.deployApplication(
                NAMESPACE, APP_NAME,
                new DeployCommand(ENV, DeployMode.IMMEDIATE, new GitDeployStrategyParam("main")), OPERATOR);

        assertEquals(NEW_ID, pipelineId);
        InOrder order = inOrder(pipelineBuildExecutor, pipelineRepository, eventPublisher);
        order.verify(pipelineBuildExecutor).submit(any(), any(), any(), any());
        order.verify(pipelineRepository).save(any(Pipeline.class));
        ArgumentCaptor<PipelineNotificationEvent> eventCaptor = ArgumentCaptor.forClass(PipelineNotificationEvent.class);
        order.verify(eventPublisher).publishEvent(eventCaptor.capture());

        PipelineNotificationEvent event = eventCaptor.getValue();
        assertEquals(PipelineNotificationType.CREATED, event.type());
        assertEquals("registry.example.com/team/demo:" + NEW_ID, event.artifact());
    }
}
