package com.github.wellch4n.oops.application.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.ApplicationResourceUsage;
import com.github.wellch4n.oops.application.dto.EnvironmentResourceUsageReport;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.application.port.ClusterNodeGateway;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider.ApplicationKey;
import com.github.wellch4n.oops.application.port.EnvironmentResourceUsageProvider.ReplicaUsageStats;
import com.github.wellch4n.oops.application.port.repository.ApplicationRepository;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.application.port.repository.UserRepository;
import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.identity.User;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class ResourceUsageServiceTests {

    private static final String ENV = "prod";
    private static final long MIB = 1024L * 1024L;
    private static final long GIB = 1024L * MIB;

    private EnvironmentRepository environmentRepository;
    private ApplicationRepository applicationRepository;
    private UserRepository userRepository;
    private EnvironmentResourceUsageProvider usageProvider;
    private ClusterNodeGateway clusterNodeGateway;
    private ResourceUsageService service;
    private Environment prod;

    @BeforeEach
    void setUp() {
        environmentRepository = mock(EnvironmentRepository.class);
        applicationRepository = mock(ApplicationRepository.class);
        userRepository = mock(UserRepository.class);
        usageProvider = mock(EnvironmentResourceUsageProvider.class);
        clusterNodeGateway = mock(ClusterNodeGateway.class);

        prod = new Environment();
        prod.setName(ENV);
        when(environmentRepository.findFirstByName(ENV)).thenReturn(prod);
        when(clusterNodeGateway.getNodes(prod)).thenReturn(List.of(node(16_000L, 64L * GIB)));

        service = new ResourceUsageService(
                environmentRepository, applicationRepository, userRepository, usageProvider, clusterNodeGateway);
    }

    @Test
    void ranksLargeLowPeakAppsAheadOfSmallOrBurstyApps() {
        Application bigWaste = app("team-a", "big-api", "u1",
                runtimeSpec("team-a", "big-api", ENV, 2, "4", "8", "4096", "8192"));
        Application burstyApp = app("team-a", "bursty-api", "u2",
                runtimeSpec("team-a", "bursty-api", ENV, 2, "4", "8", "4096", "8192"));
        Application tinyIdle = app("team-a", "tiny-job", "u2",
                runtimeSpec("team-a", "tiny-job", ENV, 1, "100m", "200m", "128", "256"));
        Application scaledDown = app("team-a", "stopped-app", "u1",
                runtimeSpec("team-a", "stopped-app", ENV, 0, "4", "8", "4096", "8192"));

        when(applicationRepository.findByEnvironmentWithRuntimeSpec(ENV))
                .thenReturn(List.of(burstyApp, tinyIdle, bigWaste, scaledDown));
        when(userRepository.findAllById(Set.of("u1", "u2")))
                .thenReturn(List.of(user("u1", "alice"), user("u2", "bob")));

        when(usageProvider.query(eq(prod), eq(Duration.ofHours(24)))).thenReturn(Map.of(
                // big-api: low avg AND low peak (2 active + 1 ignored historical scaled-down ordinal 2)
                new ApplicationKey("team-a", "big-api"), List.of(
                        new ReplicaUsageStats(0, 400L, 900L, 512L * MIB, 1024L * MIB),
                        new ReplicaUsageStats(1, 400L, 700L, 512L * MIB, 1024L * MIB),
                        new ReplicaUsageStats(2, 3000L, 3000L, 3000L * MIB, 3000L * MIB)),
                // bursty-api: very low avg, but peak saturates allocation -> little safe reclaimable headroom
                new ApplicationKey("team-a", "bursty-api"), List.of(
                        new ReplicaUsageStats(0, 100L, 3900L, 256L * MIB, 3900L * MIB),
                        new ReplicaUsageStats(1, 100L, 3900L, 256L * MIB, 3900L * MIB)),
                // tiny-job: 5% CPU utilization but tiny allocation
                new ApplicationKey("team-a", "tiny-job"), List.of(
                        new ReplicaUsageStats(0, 5L, 10L, 16L * MIB, 32L * MIB)),
                // stopped-app: historical replica from before scaling to 0 must be ignored
                new ApplicationKey("team-a", "stopped-app"), List.of(
                        new ReplicaUsageStats(0, 100L, 200L, 100L * MIB, 200L * MIB))
        ));

        EnvironmentResourceUsageReport report = service.getEnvironmentUsage(ENV, null);

        assertEquals(ENV, report.environment());
        assertEquals("24h", report.range());
        assertEquals(16_000L, report.clusterCpuAllocatableMillis());
        assertEquals(64L * GIB, report.clusterMemoryAllocatableBytes());
        assertEquals(List.of("big-api", "bursty-api", "tiny-job", "stopped-app"),
                report.applications().stream().map(ApplicationResourceUsage::applicationName).toList());

        ApplicationResourceUsage first = report.applications().getFirst();
        assertEquals("alice", first.ownerName());
        assertEquals(2, first.replicas());
        assertEquals(2, first.reportedPods());
        assertEquals(8000L, first.cpuAllocatedMillis());
        assertFalse(first.cpuAllocatedFromLimit());
        assertEquals(800L, first.cpuAvgMillis());
        assertEquals(1600L, first.cpuPeakMillis());
        assertEquals(10.0d, first.cpuAvgUtilizationPercent());
        assertEquals(20.0d, first.cpuPeakUtilizationPercent());
        assertEquals(7200L, first.cpuAvgIdleMillis());
        assertEquals(6400L, first.cpuPeakIdleMillis());

        assertEquals(8L * GIB, first.memoryAllocatedBytes());
        assertEquals(1L * GIB, first.memoryAvgBytes());
        assertEquals(2L * GIB, first.memoryPeakBytes());
        assertEquals(12.5d, first.memoryAvgUtilizationPercent());
        assertEquals(25.0d, first.memoryPeakUtilizationPercent());
        assertEquals(7L * GIB, first.memoryAvgIdleBytes());
        assertEquals(6L * GIB, first.memoryPeakIdleBytes());

        ApplicationResourceUsage stopped = report.applications().get(3);
        assertEquals(0, stopped.replicas());
        assertEquals(0, stopped.reportedPods());
        assertNull(stopped.cpuAllocatedMillis());
        assertNull(stopped.cpuAvgMillis());
    }

    @Test
    void normalizesCompositeWasteByActualClusterCpuMemoryRatio() {
        // Memory-scarce 8C / 16GiB cluster (1:2 ratio):
        // mem-heavy idles 4 GiB (25% of cluster memory), cpu-heavy idles 1.5 cores (18.75% of cluster CPU).
        // Under hardcoded 1:4, cpu-heavy (1.5) would beat mem-heavy (1.0); under cluster normalization, mem-heavy wins.
        when(clusterNodeGateway.getNodes(prod)).thenReturn(List.of(node(8_000L, 16L * GIB)));

        Application cpuHeavy = app("team-a", "cpu-heavy", "u1",
                runtimeSpec("team-a", "cpu-heavy", ENV, 1, "2", "2", "1024", "1024"));
        Application memHeavy = app("team-a", "mem-heavy", "u1",
                runtimeSpec("team-a", "mem-heavy", ENV, 1, "500m", "500m", "5120", "5120"));

        when(applicationRepository.findByEnvironmentWithRuntimeSpec(ENV))
                .thenReturn(List.of(cpuHeavy, memHeavy));
        when(userRepository.findAllById(Set.of("u1"))).thenReturn(List.of(user("u1", "alice")));
        when(usageProvider.query(eq(prod), any())).thenReturn(Map.of(
                new ApplicationKey("team-a", "cpu-heavy"), List.of(
                        new ReplicaUsageStats(0, 500L, 500L, 1024L * MIB, 1024L * MIB)),
                new ApplicationKey("team-a", "mem-heavy"), List.of(
                        new ReplicaUsageStats(0, 500L, 500L, 1024L * MIB, 1024L * MIB))
        ));

        EnvironmentResourceUsageReport report = service.getEnvironmentUsage(ENV, "24h");
        assertEquals(List.of("mem-heavy", "cpu-heavy"),
                report.applications().stream().map(ApplicationResourceUsage::applicationName).toList());
    }

    @Test
    void fallsBackGracefullyWhenClusterNodeCapacityCannotBeRead() {
        when(clusterNodeGateway.getNodes(prod)).thenThrow(new RuntimeException("forbidden"));
        Application app = app("team-a", "api", "u1",
                runtimeSpec("team-a", "api", ENV, 1, "2", "2", "1024", "1024"));
        when(applicationRepository.findByEnvironmentWithRuntimeSpec(ENV)).thenReturn(List.of(app));
        when(userRepository.findAllById(Set.of("u1"))).thenReturn(List.of(user("u1", "alice")));
        when(usageProvider.query(eq(prod), any())).thenReturn(Map.of(
                new ApplicationKey("team-a", "api"), List.of(
                        new ReplicaUsageStats(0, 100L, 200L, 256L * MIB, 512L * MIB))
        ));

        EnvironmentResourceUsageReport report = service.getEnvironmentUsage(ENV, "24h");
        assertNull(report.clusterCpuAllocatableMillis());
        assertNull(report.clusterMemoryAllocatableBytes());
        assertEquals(1, report.applications().size());
    }

    @Test
    void distinguishesUnconfiguredReplicasFromExplicitZeroReplicas() {
        Application unconfigured = app("team-a", "no-spec", "u1", null);
        when(applicationRepository.findByEnvironmentWithRuntimeSpec(ENV)).thenReturn(List.of(unconfigured));
        when(userRepository.findAllById(Set.of("u1"))).thenReturn(List.of(user("u1", "alice")));
        when(usageProvider.query(eq(prod), any())).thenReturn(Map.of(
                new ApplicationKey("team-a", "no-spec"), List.of(
                        new ReplicaUsageStats(0, 120L, 240L, 64L * MIB, 128L * MIB))
        ));

        EnvironmentResourceUsageReport report = service.getEnvironmentUsage(ENV, "24h");
        ApplicationResourceUsage item = report.applications().getFirst();

        assertNull(item.replicas());
        assertEquals(1, item.reportedPods());
        assertNull(item.cpuAllocatedMillis());
        assertEquals(120L, item.cpuAvgMillis());
    }

    @Test
    void fallsBackToLimitWhenRequestIsOmittedMatchingKubernetesScheduling() {
        Application app = app("team-a", "limit-only", "u1",
                runtimeSpec("team-a", "limit-only", ENV, 1, null, "2", null, "1024"));
        when(applicationRepository.findByEnvironmentWithRuntimeSpec(ENV)).thenReturn(List.of(app));
        when(userRepository.findAllById(Set.of("u1"))).thenReturn(List.of(user("u1", "alice")));
        when(usageProvider.query(eq(prod), any())).thenReturn(Map.of(
                new ApplicationKey("team-a", "limit-only"), List.of(
                        new ReplicaUsageStats(0, 500L, 1000L, 256L * MIB, 512L * MIB))
        ));

        EnvironmentResourceUsageReport report = service.getEnvironmentUsage(ENV, "7d");
        ApplicationResourceUsage item = report.applications().getFirst();

        assertEquals(2000L, item.cpuAllocatedMillis());
        assertNull(item.cpuRequestMillis());
        assertEquals(2000L, item.cpuLimitMillis());
        assertTrue(item.cpuAllocatedFromLimit());
        assertEquals(25.0d, item.cpuAvgUtilizationPercent());

        assertEquals(1024L * MIB, item.memoryAllocatedBytes());
        assertNull(item.memoryRequestBytes());
        assertEquals(1024L * MIB, item.memoryLimitBytes());
        assertTrue(item.memoryAllocatedFromLimit());
        assertEquals(25.0d, item.memoryAvgUtilizationPercent());
    }

    @Test
    void validatesRangeAndEnvironment() {
        assertEquals(Duration.ofDays(7), ResourceUsageService.parseRange("7d"));
        assertEquals(Duration.ofDays(30), ResourceUsageService.parseRange("60d"));
        assertThrows(BizException.class, () -> ResourceUsageService.parseRange("0h"));
        assertThrows(BizException.class, () -> ResourceUsageService.parseRange("bad"));
        assertThrows(BizException.class, () -> service.getEnvironmentUsage("missing", "24h"));
    }

    private static NodeStatusView node(long cpuMillis, long memoryBytes) {
        NodeStatusView view = new NodeStatusView();
        view.setCpuAllocatableMillis(cpuMillis);
        view.setMemoryAllocatableBytes(memoryBytes);
        return view;
    }

    private static Application app(String namespace, String name, String owner, ApplicationRuntimeSpec runtimeSpec) {
        Application app = new Application();
        app.setNamespace(namespace);
        app.setName(name);
        app.setOwner(owner);
        app.setRuntimeSpec(runtimeSpec);
        return app;
    }

    private static User user(String id, String username) {
        User user = new User();
        user.setId(id);
        user.setUsername(username);
        return user;
    }

    private static ApplicationRuntimeSpec runtimeSpec(String namespace,
                                                      String appName,
                                                      String env,
                                                      Integer replicas,
                                                      String cpuReq,
                                                      String cpuLim,
                                                      String memReq,
                                                      String memLim) {
        ApplicationRuntimeSpec spec = new ApplicationRuntimeSpec();
        spec.setNamespace(namespace);
        spec.setApplicationName(appName);
        ApplicationRuntimeSpec.EnvironmentConfig cfg = new ApplicationRuntimeSpec.EnvironmentConfig();
        cfg.setEnvironment(env);
        cfg.setReplicas(replicas);
        cfg.setCpuRequest(cpuReq);
        cfg.setCpuLimit(cpuLim);
        cfg.setMemoryRequest(memReq);
        cfg.setMemoryLimit(memLim);
        spec.setEnvironmentConfigs(List.of(cfg));
        return spec;
    }
}
