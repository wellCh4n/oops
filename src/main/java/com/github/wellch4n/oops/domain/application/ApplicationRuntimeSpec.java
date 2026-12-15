package com.github.wellch4n.oops.domain.application;

import com.github.wellch4n.oops.domain.shared.BaseDomainObject;
import com.github.wellch4n.oops.shared.util.ResourceQuantities;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Objects;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
public class ApplicationRuntimeSpec extends BaseDomainObject {
    private String namespace;
    private String applicationName;
    private List<EnvironmentConfig> environmentConfigs;
    private HealthCheck healthCheck;

    public List<EnvironmentConfig> copyEnvironmentConfigs() {
        if (environmentConfigs == null || environmentConfigs.isEmpty()) {
            return Collections.emptyList();
        }
        return environmentConfigs.stream()
                .filter(Objects::nonNull)
                .map(EnvironmentConfig::copy)
                .toList();
    }

    public EnvironmentConfig findEnvironmentConfig(String environment) {
        if (environment == null || environmentConfigs == null) {
            return null;
        }
        return environmentConfigs.stream()
                .filter(config -> config != null && Objects.equals(environment, config.getEnvironment()))
                .findFirst()
                .orElse(null);
    }

    public ApplicationResourceAllocation allocationFor(String environment) {
        return ApplicationResourceAllocation.from(findEnvironmentConfig(environment));
    }

    /**
     * Reconciles one environment's live cluster values ({@code replicas} and CPU/memory requests/limits) into
     * {@link #environmentConfigs}, leaving every other environment and {@link #healthCheck} untouched.
     *
     * @return {@code true} when at least one field differed semantically and was updated; {@code false} when already
     * in sync.
     */
    public boolean syncEnvironmentConfig(
            String environment,
            Integer replicas,
            String cpuRequest,
            String cpuLimit,
            String memoryRequest,
            String memoryLimit
    ) {
        List<EnvironmentConfig> configs = environmentConfigs != null
                ? new ArrayList<>(environmentConfigs)
                : new ArrayList<>();

        EnvironmentConfig existing = configs.stream()
                .filter(config -> config != null && Objects.equals(environment, config.getEnvironment()))
                .findFirst()
                .orElse(null);

        if (existing != null) {
            boolean replicasSame = Objects.equals(existing.getReplicas(), replicas);
            boolean cpuRequestSame = ResourceQuantities.sameCpu(existing.getCpuRequest(), cpuRequest);
            boolean cpuLimitSame = ResourceQuantities.sameCpu(existing.getCpuLimit(), cpuLimit);
            boolean memoryRequestSame = ResourceQuantities.sameMemoryMib(existing.getMemoryRequest(), memoryRequest);
            boolean memoryLimitSame = ResourceQuantities.sameMemoryMib(existing.getMemoryLimit(), memoryLimit);

            if (replicasSame && cpuRequestSame && cpuLimitSame && memoryRequestSame && memoryLimitSame) {
                return false;
            }
            if (!replicasSame) {
                existing.setReplicas(replicas);
            }
            if (!cpuRequestSame) {
                existing.setCpuRequest(cpuRequest);
            }
            if (!cpuLimitSame) {
                existing.setCpuLimit(cpuLimit);
            }
            if (!memoryRequestSame) {
                existing.setMemoryRequest(memoryRequest);
            }
            if (!memoryLimitSame) {
                existing.setMemoryLimit(memoryLimit);
            }
        } else {
            EnvironmentConfig added = new EnvironmentConfig();
            added.setEnvironment(environment);
            added.setReplicas(replicas);
            added.setCpuRequest(cpuRequest);
            added.setCpuLimit(cpuLimit);
            added.setMemoryRequest(memoryRequest);
            added.setMemoryLimit(memoryLimit);
            configs.add(added);
        }

        this.environmentConfigs = configs;
        return true;
    }

    @Data
    public static class EnvironmentConfig {
        private String environment;
        private String cpuRequest;
        private String cpuLimit;
        private String memoryRequest;
        private String memoryLimit;
        private Integer replicas;

        public EnvironmentConfig copy() {
            EnvironmentConfig copy = new EnvironmentConfig();
            copy.setEnvironment(environment);
            copy.setCpuRequest(cpuRequest);
            copy.setCpuLimit(cpuLimit);
            copy.setMemoryRequest(memoryRequest);
            copy.setMemoryLimit(memoryLimit);
            copy.setReplicas(replicas);
            return copy;
        }
    }

    @Data
    public static class HealthCheck {
        private Probe liveness = new Probe();
        private Probe readiness = new Probe();

        public Probe livenessOrDefault() {
            return liveness != null ? liveness : new Probe();
        }

        public Probe readinessOrDefault() {
            return readiness != null ? readiness : new Probe();
        }

        @Data
        public static class Probe {
            public static final int DEFAULT_INITIAL_DELAY_SECONDS = 30;
            public static final int DEFAULT_PERIOD_SECONDS = 10;
            public static final int DEFAULT_TIMEOUT_SECONDS = 3;
            public static final int DEFAULT_FAILURE_THRESHOLD = 3;
            public static final String DEFAULT_PATH = "/";

            private Boolean enabled = false;
            private String path = DEFAULT_PATH;
            private Integer initialDelaySeconds = DEFAULT_INITIAL_DELAY_SECONDS;
            private Integer periodSeconds = DEFAULT_PERIOD_SECONDS;
            private Integer timeoutSeconds = DEFAULT_TIMEOUT_SECONDS;
            private Integer failureThreshold = DEFAULT_FAILURE_THRESHOLD;

            public boolean probeEnabled() {
                return Boolean.TRUE.equals(enabled) && path != null && !path.isBlank();
            }

            public String normalizedPath() {
                if (path == null || path.isBlank()) {
                    return DEFAULT_PATH;
                }
                return path.startsWith("/") ? path : "/" + path;
            }

            public int effectiveInitialDelaySeconds() {
                return initialDelaySeconds != null && initialDelaySeconds >= 0
                        ? initialDelaySeconds
                        : DEFAULT_INITIAL_DELAY_SECONDS;
            }

            public int effectivePeriodSeconds() {
                return periodSeconds != null && periodSeconds > 0
                        ? periodSeconds
                        : DEFAULT_PERIOD_SECONDS;
            }

            public int effectiveTimeoutSeconds() {
                return timeoutSeconds != null && timeoutSeconds > 0
                        ? timeoutSeconds
                        : DEFAULT_TIMEOUT_SECONDS;
            }

            public int effectiveFailureThreshold() {
                return failureThreshold != null && failureThreshold > 0
                        ? failureThreshold
                        : DEFAULT_FAILURE_THRESHOLD;
            }
        }
    }
}
