package com.github.wellch4n.oops.application.service;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.ApplicationConfigDto;
import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.port.ApplicationExpertConfigGateway;
import com.github.wellch4n.oops.application.port.ApplicationMetricsGateway;
import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.PodLogStreamGateway;
import com.github.wellch4n.oops.application.port.repository.ApplicationRepository;
import com.github.wellch4n.oops.application.port.repository.DomainRepository;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.application.port.repository.PipelineRepository;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfigPolicy;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.application.HealthCheckPolicy;
import com.github.wellch4n.oops.domain.delivery.DeploymentConcurrencyPolicy;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.routing.DomainPolicy;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.util.List;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.UnaryOperator;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.security.crypto.password.PasswordEncoder;

class ApplicationServiceRuntimeSpecSyncTests {

    private ApplicationRepository applicationRepository;
    private EnvironmentRepository environmentRepository;
    private ApplicationRuntimeGateway applicationRuntimeGateway;
    private PipelineRepository pipelineRepository;
    private ApplicationService applicationService;

    @BeforeEach
    void setUp() {
        applicationRepository = mock(ApplicationRepository.class);
        environmentRepository = mock(EnvironmentRepository.class);
        applicationRuntimeGateway = mock(ApplicationRuntimeGateway.class);
        pipelineRepository = mock(PipelineRepository.class);
        applicationService = new ApplicationService(
                applicationRepository,
                environmentRepository,
                mock(UserService.class),
                applicationRuntimeGateway,
                mock(ApplicationExpertConfigGateway.class),
                mock(ApplicationMetricsGateway.class),
                mock(PodLogStreamGateway.class),
                new ApplicationBuildConfigPolicy(),
                new HealthCheckPolicy(),
                new DomainPolicy(),
                mock(DomainRepository.class),
                mock(PasswordEncoder.class),
                pipelineRepository,
                new DeploymentConcurrencyPolicy()
        );
    }

    @Test
    void syncUpdatesTargetEnvironmentOnlyAndPreservesOtherEnvironmentsAndHealthCheck() {
        ApplicationRuntimeSpec stored = new ApplicationRuntimeSpec();
        stored.setId("spec-1");
        stored.setNamespace("team");
        stored.setApplicationName("shop");
        stored.setEnvironmentConfigs(List.of(
                envConfig("dev", 1, "0.2", "0.5", "256", "512"),
                envConfig("prod", 2, "0.5", "1", "512", "1024")));
        ApplicationRuntimeSpec.HealthCheck healthCheck = new ApplicationRuntimeSpec.HealthCheck();
        healthCheck.getReadiness().setEnabled(true);
        healthCheck.getReadiness().setPath("/healthz");
        stored.setHealthCheck(healthCheck);

        AtomicReference<ApplicationRuntimeSpec> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        ApplicationRuntimeSpecChangedEvent event = new ApplicationRuntimeSpecChangedEvent(
                "prod", "team", "shop", "uid-1", 4L, 5, "0.5", "2", "1024", "2048");

        boolean updated = applicationService.syncRuntimeSpecFromRuntime(event);

        assertThat(updated).isTrue();
        ApplicationRuntimeSpec saved = savedRef.get();
        assertThat(saved).isNotNull();
        assertThat(saved.getHealthCheck().getReadiness().getPath()).isEqualTo("/healthz");
        assertThat(saved.getEnvironmentConfigs()).hasSize(2);
        // dev untouched
        assertThat(saved.getEnvironmentConfigs().get(0))
                .isEqualTo(envConfig("dev", 1, "0.2", "0.5", "256", "512"));
        // prod updated
        assertThat(saved.getEnvironmentConfigs().get(1))
                .isEqualTo(envConfig("prod", 5, "0.5", "2", "1024", "2048"));
    }

    @Test
    void syncSkipsWriteWhenValuesMatchSemantically() {
        ApplicationRuntimeSpec stored = new ApplicationRuntimeSpec();
        stored.setEnvironmentConfigs(List.of(
                envConfig("prod", 2, "500m", "1", "512", "")));
        AtomicReference<ApplicationRuntimeSpec> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        // "0.5" == "500m", "1" == "1", "512" == "512", null == ""
        ApplicationRuntimeSpecChangedEvent event = new ApplicationRuntimeSpecChangedEvent(
                "prod", "team", "shop", "uid-1", 2L, 2, "0.5", "1", "512", null);

        boolean updated = applicationService.syncRuntimeSpecFromRuntime(event);

        assertThat(updated).isFalse();
        assertThat(savedRef.get()).isNull();
    }

    @Test
    void syncClearsFieldsWhenRemovedInClusterAndAppendsMissingEnvironment() {
        ApplicationRuntimeSpec stored = new ApplicationRuntimeSpec();
        stored.setEnvironmentConfigs(List.of(
                envConfig("prod", 2, "0.5", "1", "512", "1024")));
        AtomicReference<ApplicationRuntimeSpec> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        // Clear all resources on prod
        boolean cleared = applicationService.syncRuntimeSpecFromRuntime(
                new ApplicationRuntimeSpecChangedEvent("prod", "team", "shop", "uid-1", 3L, 2, null, null, null, null));
        assertThat(cleared).isTrue();
        assertThat(savedRef.get().getEnvironmentConfigs().getFirst())
                .isEqualTo(envConfig("prod", 2, null, null, null, null));

        // New environment entry appended when absent from environmentConfigs
        savedRef.set(null);
        boolean appended = applicationService.syncRuntimeSpecFromRuntime(
                new ApplicationRuntimeSpecChangedEvent("staging", "team", "shop", "uid-2", 1L, 1, "0.25", "1", "256", "512"));
        assertThat(appended).isTrue();
        assertThat(savedRef.get().getEnvironmentConfigs()).hasSize(2);
        assertThat(savedRef.get().getEnvironmentConfigs().get(1))
                .isEqualTo(envConfig("staging", 1, "0.25", "1", "256", "512"));
    }

    @Test
    void syncReturnsFalseWhenApplicationNotFound() {
        stubLockedUpdate(null, false, new AtomicReference<>());

        boolean updated = applicationService.syncRuntimeSpecFromRuntime(
                new ApplicationRuntimeSpecChangedEvent("prod", "team", "ghost", "uid-1", 2L, 1, null, null, null, null));

        assertThat(updated).isFalse();
    }

    @Test
    void updateApplicationRuntimeSpecAppliesOnlyChangedEnvironmentsAndThrowsWhenMissing() {
        ApplicationRuntimeSpec stored = new ApplicationRuntimeSpec();
        stored.setEnvironmentConfigs(List.of(
                envConfig("dev", 1, null, null, null, null),
                envConfig("prod", 2, "0.5", "1", "512", "1024")));
        AtomicReference<ApplicationRuntimeSpec> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        Environment prod = new Environment();
        prod.setName("prod");
        when(environmentRepository.findFirstByName("prod")).thenReturn(prod);

        // dev uses "" instead of null (no real change); prod bumps memoryLimit to 2048
        ApplicationConfigDto.RuntimeSpec request = new ApplicationConfigDto.RuntimeSpec(
                null,
                null,
                "team",
                "shop",
                List.of(
                        new ApplicationConfigDto.RuntimeEnvironmentConfig("dev", "", "", "", "", 1),
                        new ApplicationConfigDto.RuntimeEnvironmentConfig("prod", "0.5", "1", "512", "2048", 2)),
                null);

        assertThat(applicationService.updateApplicationRuntimeSpec("team", "shop", request)).isTrue();
        verify(applicationRuntimeGateway, never()).applyRuntimeSpec(any(), eq("team"), eq("shop"),
                eq(envConfig("dev", 1, "", "", "", "")));
        verify(applicationRuntimeGateway).applyRuntimeSpec(eq(prod), eq("team"), eq("shop"),
                eq(envConfig("prod", 2, "0.5", "1", "512", "2048")));

        // Missing application throws BizException
        stubLockedUpdate(null, false, new AtomicReference<>());
        assertThatThrownBy(() -> applicationService.updateApplicationRuntimeSpec("team", "missing", request))
                .isInstanceOf(BizException.class)
                .hasMessage("Application not found");
    }

    @Test
    void activeRolloutBlocksRuntimeSpecUpdateForApplication() {
        when(pipelineRepository.existsByNamespaceAndApplicationNameAndStatusIn(
                eq("team"), eq("shop"), any())).thenReturn(true);

        ApplicationConfigDto.RuntimeSpec request = new ApplicationConfigDto.RuntimeSpec(
                null, null, "team", "shop",
                List.of(new ApplicationConfigDto.RuntimeEnvironmentConfig("dev", "", "", "", "", 2)),
                null);
        assertThatThrownBy(() -> applicationService.updateApplicationRuntimeSpec("team", "shop", request))
                .isInstanceOf(BizException.class)
                .hasMessage("Cannot modify runtime spec while a rollout is active");
    }

    @SuppressWarnings("unchecked")
    private void stubLockedUpdate(
            ApplicationRuntimeSpec current,
            boolean applicationFound,
            AtomicReference<ApplicationRuntimeSpec> savedRef
    ) {
        doAnswer(invocation -> {
            if (!applicationFound) {
                return new ApplicationRepository.RuntimeSpecUpdateResult(false, false, null);
            }
            UnaryOperator<ApplicationRuntimeSpec> updater = invocation.getArgument(2);
            ApplicationRuntimeSpec next = updater.apply(current);
            if (next == null) {
                return new ApplicationRepository.RuntimeSpecUpdateResult(true, false, current);
            }
            savedRef.set(next);
            return new ApplicationRepository.RuntimeSpecUpdateResult(true, true, next);
        }).when(applicationRepository).updateRuntimeSpecLocked(any(), any(), any());
    }

    private static ApplicationRuntimeSpec.EnvironmentConfig envConfig(
            String env, Integer replicas, String cpuReq, String cpuLim, String memReq, String memLim) {
        ApplicationRuntimeSpec.EnvironmentConfig config = new ApplicationRuntimeSpec.EnvironmentConfig();
        config.setEnvironment(env);
        config.setReplicas(replicas);
        config.setCpuRequest(cpuReq);
        config.setCpuLimit(cpuLim);
        config.setMemoryRequest(memReq);
        config.setMemoryLimit(memLim);
        return config;
    }
}
