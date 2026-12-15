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
import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.port.ApplicationExpertConfigGateway;
import com.github.wellch4n.oops.application.port.ApplicationMetricsGateway;
import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.PodLogStreamGateway;
import com.github.wellch4n.oops.application.port.repository.ApplicationRepository;
import com.github.wellch4n.oops.application.port.repository.DomainRepository;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfigPolicy;
import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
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

class ApplicationServiceExpertConfigSyncTests {

    private ApplicationRepository applicationRepository;
    private EnvironmentRepository environmentRepository;
    private ApplicationExpertConfigGateway applicationExpertConfigGateway;
    private ApplicationService applicationService;

    @BeforeEach
    void setUp() {
        applicationRepository = mock(ApplicationRepository.class);
        environmentRepository = mock(EnvironmentRepository.class);
        applicationExpertConfigGateway = mock(ApplicationExpertConfigGateway.class);
        applicationService = new ApplicationService(
                applicationRepository,
                environmentRepository,
                mock(UserService.class),
                mock(ApplicationRuntimeGateway.class),
                applicationExpertConfigGateway,
                mock(ApplicationMetricsGateway.class),
                mock(PodLogStreamGateway.class),
                new ApplicationBuildConfigPolicy(),
                new HealthCheckPolicy(),
                new DomainPolicy(),
                mock(DomainRepository.class),
                mock(PasswordEncoder.class),
                mock(com.github.wellch4n.oops.application.port.repository.PipelineRepository.class),
                new DeploymentConcurrencyPolicy()
        );
    }

    @Test
    void syncUpdatesTargetEnvironmentOnlyAndPreservesOtherEnvironmentsAndScheduledRestart() {
        ApplicationExpertConfig stored = new ApplicationExpertConfig();
        stored.setId("expert-1");
        stored.setNamespace("team");
        stored.setApplicationName("shop");
        stored.setEnvironmentConfigs(List.of(
                envConfig("dev", "dev-sa", "NORMAL", false, null, List.of()),
                envConfig("prod", "old-sa", "NORMAL", true, "0 4 * * *", List.of("node-1"))));

        AtomicReference<ApplicationExpertConfig> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        ApplicationExpertConfigChangedEvent event = new ApplicationExpertConfigChangedEvent(
                "prod", "team", "shop", "uid-1", 4L,
                "new-sa", true, "HIGH", true, List.of("node-2", "node-3"));

        boolean updated = applicationService.syncExpertConfigFromRuntime(event);

        assertThat(updated).isTrue();
        ApplicationExpertConfig saved = savedRef.get();
        assertThat(saved).isNotNull();
        assertThat(saved.getEnvironmentConfigs()).hasSize(2);
        // dev untouched
        assertThat(saved.getEnvironmentConfigs().get(0))
                .isEqualTo(envConfig("dev", "dev-sa", "NORMAL", false, null, List.of()));
        // prod updated while keeping scheduledRestart fields
        assertThat(saved.getEnvironmentConfigs().get(1))
                .isEqualTo(envConfig("prod", "new-sa", "HIGH", true, "0 4 * * *", List.of("node-2", "node-3")));
    }

    @Test
    void syncSkipsWriteWhenValuesMatchSemantically() {
        ApplicationExpertConfig stored = new ApplicationExpertConfig();
        stored.setEnvironmentConfigs(List.of(
                envConfig("prod", "", null, false, null, List.of("node-b", "node-a"))));
        AtomicReference<ApplicationExpertConfig> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        // "" == "default"/null, null == "NORMAL", ["node-b", "node-a"] == ["node-a", "node-b"]
        ApplicationExpertConfigChangedEvent event = new ApplicationExpertConfigChangedEvent(
                "prod", "team", "shop", "uid-1", 2L,
                null, true, "NORMAL", true, List.of("node-a", "node-b"));

        boolean updated = applicationService.syncExpertConfigFromRuntime(event);

        assertThat(updated).isFalse();
        assertThat(savedRef.get()).isNull();
    }

    @Test
    void syncLeavesUnmanagedPriorityAndNodeAffinityUntouchedWhileStillSyncingServiceAccount() {
        ApplicationExpertConfig stored = new ApplicationExpertConfig();
        stored.setEnvironmentConfigs(List.of(
                envConfig("prod", "old-sa", "HIGH", true, "0 3 * * *", List.of("node-1"))));
        AtomicReference<ApplicationExpertConfig> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        ApplicationExpertConfigChangedEvent event = new ApplicationExpertConfigChangedEvent(
                "prod", "team", "shop", "uid-1", 5L,
                "new-sa", false, null, false, null);

        boolean updated = applicationService.syncExpertConfigFromRuntime(event);

        assertThat(updated).isTrue();
        assertThat(savedRef.get().getEnvironmentConfigs().getFirst())
                .isEqualTo(envConfig("prod", "new-sa", "HIGH", true, "0 3 * * *", List.of("node-1")));
    }

    @Test
    void syncAppendsNewEnvironmentOnlyWhenNonDefaultAndSkipsAllDefaultForMissingRow() {
        ApplicationExpertConfig stored = new ApplicationExpertConfig();
        stored.setEnvironmentConfigs(List.of());
        AtomicReference<ApplicationExpertConfig> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        // All defaults for missing env -> skip creating empty row
        boolean noOp = applicationService.syncExpertConfigFromRuntime(new ApplicationExpertConfigChangedEvent(
                "prod", "team", "shop", "uid-1", 2L, null, true, "NORMAL", true, List.of()));
        assertThat(noOp).isFalse();
        assertThat(savedRef.get()).isNull();

        // Non-default priority -> append entry
        boolean appended = applicationService.syncExpertConfigFromRuntime(new ApplicationExpertConfigChangedEvent(
                "prod", "team", "shop", "uid-1", 3L, null, true, "LOW", true, List.of("node-9")));
        assertThat(appended).isTrue();
        assertThat(savedRef.get().getEnvironmentConfigs())
                .containsExactly(envConfig("prod", null, "LOW", false, null, List.of("node-9")));
    }

    @Test
    void updateApplicationExpertConfigUsesRowLockAndAppliesOnlyChangedEnvironments() {
        ApplicationExpertConfig stored = new ApplicationExpertConfig();
        stored.setEnvironmentConfigs(List.of(
                envConfig("dev", "default", "NORMAL", false, null, List.of("node-a", "node-b")),
                envConfig("prod", "old-sa", "NORMAL", false, null, List.of())));
        AtomicReference<ApplicationExpertConfig> savedRef = new AtomicReference<>();
        stubLockedUpdate(stored, true, savedRef);

        Environment prod = new Environment();
        prod.setName("prod");
        when(environmentRepository.findFirstByName("prod")).thenReturn(prod);

        // dev semantically unchanged ("default" == "", node order reversed); prod changes SA + priority
        ApplicationConfigDto.ExpertConfig request = new ApplicationConfigDto.ExpertConfig(
                null,
                null,
                "team",
                "shop",
                List.of(
                        new ApplicationConfigDto.ExpertEnvironmentConfig("dev", "", "NORMAL", false, "", List.of("node-b", "node-a")),
                        new ApplicationConfigDto.ExpertEnvironmentConfig("prod", "new-sa", "HIGH", false, "", List.of())));

        assertThat(applicationService.updateApplicationExpertConfig("team", "shop", request)).isTrue();
        verify(applicationExpertConfigGateway, never()).applyExpertConfig(any(), eq("team"), eq("shop"),
                eq(envConfig("dev", "", "NORMAL", false, "", List.of("node-b", "node-a"))));
        verify(applicationExpertConfigGateway).applyExpertConfig(eq(prod), eq("team"), eq("shop"),
                eq(envConfig("prod", "new-sa", "HIGH", false, "", List.of())));

        // Invalid cron rejected before locking
        ApplicationConfigDto.ExpertConfig badCron = new ApplicationConfigDto.ExpertConfig(
                null, null, "team", "shop",
                List.of(new ApplicationConfigDto.ExpertEnvironmentConfig("prod", "", "NORMAL", true, "not-a-cron", List.of())));
        assertThatThrownBy(() -> applicationService.updateApplicationExpertConfig("team", "shop", badCron))
                .isInstanceOf(BizException.class)
                .hasMessageContaining("Invalid cron expression");

        // Missing application throws BizException
        stubLockedUpdate(null, false, new AtomicReference<>());
        assertThatThrownBy(() -> applicationService.updateApplicationExpertConfig("team", "missing", request))
                .isInstanceOf(BizException.class)
                .hasMessage("Application not found");
    }

    @SuppressWarnings("unchecked")
    private void stubLockedUpdate(
            ApplicationExpertConfig current,
            boolean applicationFound,
            AtomicReference<ApplicationExpertConfig> savedRef
    ) {
        doAnswer(invocation -> {
            if (!applicationFound) {
                return new ApplicationRepository.ExpertConfigUpdateResult(false, false, null);
            }
            UnaryOperator<ApplicationExpertConfig> updater = invocation.getArgument(2);
            ApplicationExpertConfig next = updater.apply(current);
            if (next == null) {
                return new ApplicationRepository.ExpertConfigUpdateResult(true, false, current);
            }
            savedRef.set(next);
            return new ApplicationRepository.ExpertConfigUpdateResult(true, true, next);
        }).when(applicationRepository).updateExpertConfigLocked(any(), any(), any());
    }

    private static ApplicationExpertConfig.EnvironmentConfig envConfig(
            String env, String sa, String priority, boolean restartEnabled, String restartCron, List<String> nodeNames) {
        ApplicationExpertConfig.EnvironmentConfig config = new ApplicationExpertConfig.EnvironmentConfig();
        config.setEnvironment(env);
        config.setServiceAccountName(sa);
        config.setPriority(priority);
        config.setScheduledRestartEnabled(restartEnabled);
        config.setScheduledRestartCron(restartCron);
        config.setNodeNames(nodeNames);
        return config;
    }
}
