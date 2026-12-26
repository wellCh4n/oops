package com.github.wellch4n.oops.application.dto;

import com.github.wellch4n.oops.domain.application.Application;
import com.github.wellch4n.oops.domain.application.ApplicationBuildConfig;
import com.github.wellch4n.oops.domain.application.ApplicationEnvironment;
import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.application.ApplicationServiceConfig;
import com.github.wellch4n.oops.domain.application.GitSourceConfig;
import com.github.wellch4n.oops.domain.application.ImageSourceConfig;
import com.github.wellch4n.oops.domain.application.ZipSourceConfig;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.domain.shared.BuildVariable;
import com.github.wellch4n.oops.domain.shared.DockerFileType;
import java.time.LocalDateTime;
import java.util.List;
import java.util.function.Function;
import org.apache.commons.lang3.StringUtils;

public final class ApplicationConfigDto {
    private ApplicationConfigDto() {
    }

    /**
     * @param environments the environment bindings, saved together with the profile because the
     *                     basic-info editor edits both on one form. {@code null} on update means
     *                     "leave the bindings as they are"; ignored on create.
     */
    public record Profile(
            String id,
            LocalDateTime createdTime,
            String name,
            String description,
            String icon,
            String namespace,
            String owner,
            List<String> collaborators,
            List<EnvironmentBinding> environments
    ) {
        public Application toDomain() {
            Application application = new Application();
            application.setId(id);
            application.setCreatedTime(createdTime);
            application.setName(name);
            application.setDescription(description);
            application.changeIcon(icon);
            application.setNamespace(namespace);
            application.setOwner(owner);
            return application;
        }
    }

    public record BuildConfig(
            String id,
            LocalDateTime createdTime,
            String namespace,
            String applicationName,
            ApplicationSourceType sourceType,
            /** Git URL, used when sourceType is GIT. */
            String repository,
            /**
             * Image name without a tag, used when sourceType is IMAGE. Separate from
             * {@code repository} so an application that switches between the two sources keeps both.
             */
            String image,
            DockerFileConfig dockerFileConfig,
            String buildImage,
            List<BuildEnvironmentConfig> environmentConfigs
    ) {
        public static BuildConfig from(ApplicationBuildConfig config) {
            if (config == null) {
                return null;
            }
            return new BuildConfig(
                    config.getId(),
                    config.getCreatedTime(),
                    config.getNamespace(),
                    config.getApplicationName(),
                    config.getSourceType(),
                    config.repository(),
                    config.image(),
                    DockerFileConfig.from(config.getDockerFileConfig()),
                    config.getBuildImage(),
                    map(config.getEnvironmentConfigs(), BuildEnvironmentConfig::from)
            );
        }

        public ApplicationBuildConfig toDomain() {
            ApplicationBuildConfig config = new ApplicationBuildConfig();
            config.setId(id);
            config.setCreatedTime(createdTime);
            config.setNamespace(namespace);
            config.setApplicationName(applicationName);
            config.setSourceType(sourceType);
            config.setSourceConfig(switch (sourceType != null ? sourceType : ApplicationSourceType.GIT) {
                case GIT -> new GitSourceConfig(repository);
                case ZIP -> new ZipSourceConfig();
                case IMAGE -> new ImageSourceConfig(image);
            });
            config.setDockerFileConfig(dockerFileConfig != null ? dockerFileConfig.toDomain() : null);
            config.setBuildImage(buildImage);
            config.setEnvironmentConfigs(environmentConfigs == null
                    ? null
                    : environmentConfigs.stream()
                            .filter(entry -> entry != null)
                            .map(BuildEnvironmentConfig::toDomain)
                            .toList());
            return config;
        }
    }

    public record DockerFileConfig(
            DockerFileType type,
            String path,
            String content
    ) {
        public static DockerFileConfig from(ApplicationBuildConfig.DockerFileConfig config) {
            if (config == null) {
                return null;
            }
            return new DockerFileConfig(config.getType(), config.getPath(), config.getContent());
        }

        public ApplicationBuildConfig.DockerFileConfig toDomain() {
            ApplicationBuildConfig.DockerFileConfig config = new ApplicationBuildConfig.DockerFileConfig();
            config.setType(type);
            config.setPath(path);
            config.setContent(content);
            return config;
        }
    }

    public record BuildEnvironmentConfig(
            String environment,
            String buildCommand,
            /** {@code null} when the caller did not send the field, which an update reads as unchanged. */
            List<BuildVariable> buildVariables
    ) {
        public static BuildEnvironmentConfig from(ApplicationBuildConfig.EnvironmentConfig config) {
            if (config == null) {
                return null;
            }
            return new BuildEnvironmentConfig(
                    config.getEnvironment(), config.getBuildCommand(), config.getBuildVariables());
        }

        public ApplicationBuildConfig.EnvironmentConfig toDomain() {
            ApplicationBuildConfig.EnvironmentConfig config = new ApplicationBuildConfig.EnvironmentConfig();
            config.setEnvironment(environment);
            config.setBuildCommand(buildCommand);
            config.setBuildVariables(buildVariables);
            return config;
        }
    }

    public record RuntimeSpec(
            String id,
            LocalDateTime createdTime,
            String namespace,
            String applicationName,
            List<RuntimeEnvironmentConfig> environmentConfigs,
            HealthCheck healthCheck
    ) {
        public static RuntimeSpec from(ApplicationRuntimeSpec spec) {
            if (spec == null) {
                return null;
            }
            return new RuntimeSpec(
                    spec.getId(),
                    spec.getCreatedTime(),
                    spec.getNamespace(),
                    spec.getApplicationName(),
                    map(spec.getEnvironmentConfigs(), RuntimeEnvironmentConfig::from),
                    HealthCheck.from(spec.getHealthCheck())
            );
        }

        public ApplicationRuntimeSpec toDomain() {
            ApplicationRuntimeSpec spec = new ApplicationRuntimeSpec();
            spec.setId(id);
            spec.setCreatedTime(createdTime);
            spec.setNamespace(namespace);
            spec.setApplicationName(applicationName);
            spec.setEnvironmentConfigs(map(environmentConfigs, RuntimeEnvironmentConfig::toDomain));
            spec.setHealthCheck(healthCheck != null ? healthCheck.toDomain() : null);
            return spec;
        }
    }

    public record RuntimeEnvironmentConfig(
            String environment,
            String cpuRequest,
            String cpuLimit,
            String memoryRequest,
            String memoryLimit,
            Integer replicas
    ) {
        public static RuntimeEnvironmentConfig from(ApplicationRuntimeSpec.EnvironmentConfig config) {
            if (config == null) {
                return null;
            }
            return new RuntimeEnvironmentConfig(
                    config.getEnvironment(),
                    config.getCpuRequest(),
                    config.getCpuLimit(),
                    config.getMemoryRequest(),
                    config.getMemoryLimit(),
                    config.getReplicas()
            );
        }

        public ApplicationRuntimeSpec.EnvironmentConfig toDomain() {
            ApplicationRuntimeSpec.EnvironmentConfig config = new ApplicationRuntimeSpec.EnvironmentConfig();
            config.setEnvironment(environment);
            config.setCpuRequest(cpuRequest);
            config.setCpuLimit(cpuLimit);
            config.setMemoryRequest(memoryRequest);
            config.setMemoryLimit(memoryLimit);
            config.setReplicas(replicas);
            return config;
        }
    }

    public record HealthCheck(
            Probe liveness,
            Probe readiness
    ) {
        public static HealthCheck from(ApplicationRuntimeSpec.HealthCheck healthCheck) {
            if (healthCheck == null) {
                return null;
            }
            return new HealthCheck(
                    Probe.from(healthCheck.getLiveness()),
                    Probe.from(healthCheck.getReadiness())
            );
        }

        public ApplicationRuntimeSpec.HealthCheck toDomain() {
            ApplicationRuntimeSpec.HealthCheck healthCheck = new ApplicationRuntimeSpec.HealthCheck();
            healthCheck.setLiveness(liveness != null ? liveness.toDomain() : null);
            healthCheck.setReadiness(readiness != null ? readiness.toDomain() : null);
            return healthCheck;
        }
    }

    public record Probe(
            Boolean enabled,
            String path,
            Integer initialDelaySeconds,
            Integer periodSeconds,
            Integer timeoutSeconds,
            Integer failureThreshold
    ) {
        public static Probe from(ApplicationRuntimeSpec.HealthCheck.Probe probe) {
            if (probe == null) {
                return null;
            }
            return new Probe(
                    probe.getEnabled(),
                    probe.getPath(),
                    probe.getInitialDelaySeconds(),
                    probe.getPeriodSeconds(),
                    probe.getTimeoutSeconds(),
                    probe.getFailureThreshold()
            );
        }

        public ApplicationRuntimeSpec.HealthCheck.Probe toDomain() {
            ApplicationRuntimeSpec.HealthCheck.Probe probe = new ApplicationRuntimeSpec.HealthCheck.Probe();
            probe.setEnabled(enabled);
            probe.setPath(path);
            probe.setInitialDelaySeconds(initialDelaySeconds);
            probe.setPeriodSeconds(periodSeconds);
            probe.setTimeoutSeconds(timeoutSeconds);
            probe.setFailureThreshold(failureThreshold);
            return probe;
        }
    }

    public record EnvironmentBinding(
            String id,
            LocalDateTime createdTime,
            String namespace,
            String applicationName,
            String environment
    ) {
        public static EnvironmentBinding from(ApplicationEnvironment environment) {
            if (environment == null) {
                return null;
            }
            return new EnvironmentBinding(
                    environment.getId(),
                    environment.getCreatedTime(),
                    environment.getNamespace(),
                    environment.getApplicationName(),
                    environment.getEnvironment()
            );
        }

        public ApplicationEnvironment toDomain() {
            ApplicationEnvironment applicationEnvironment = new ApplicationEnvironment();
            applicationEnvironment.setId(id);
            applicationEnvironment.setCreatedTime(createdTime);
            applicationEnvironment.setNamespace(namespace);
            applicationEnvironment.setApplicationName(applicationName);
            applicationEnvironment.setEnvironment(environment);
            return applicationEnvironment;
        }
    }

    public record ServiceConfig(
            String id,
            LocalDateTime createdTime,
            String namespace,
            String applicationName,
            Integer port,
            List<Integer> internalPorts,
            List<ServiceEnvironmentConfig> environmentConfigs
    ) {
        public static ServiceConfig from(ApplicationServiceConfig config) {
            if (config == null) {
                return null;
            }
            return new ServiceConfig(
                    config.getId(),
                    config.getCreatedTime(),
                    config.getNamespace(),
                    config.getApplicationName(),
                    config.getPort(),
                    config.getInternalPorts(),
                    map(config.getEnvironmentConfigs(), ServiceEnvironmentConfig::from)
            );
        }

        public ApplicationServiceConfig toDomain() {
            ApplicationServiceConfig config = new ApplicationServiceConfig();
            config.setId(id);
            config.setCreatedTime(createdTime);
            config.setNamespace(namespace);
            config.setApplicationName(applicationName);
            config.setPort(port);
            config.setInternalPorts(internalPorts);
            config.setEnvironmentConfigs(map(environmentConfigs, ServiceEnvironmentConfig::toDomain));
            return config;
        }
    }

    /**
     * @param basicAuthPassword    write-only plaintext password; blank on update means "keep the
     *                             stored one". Always null on the way out.
     * @param basicAuthPasswordSet read-only marker telling the UI a password is already stored, so
     *                             it can offer "leave blank to keep" instead of the hash itself.
     */
    public record ServiceEnvironmentConfig(
            String environment,
            String host,
            Boolean https,
            Boolean basicAuthEnabled,
            String basicAuthUsername,
            String basicAuthPassword,
            Boolean basicAuthPasswordSet
    ) {
        public static ServiceEnvironmentConfig from(ApplicationServiceConfig.EnvironmentConfig config) {
            if (config == null) {
                return null;
            }
            return new ServiceEnvironmentConfig(
                    config.getEnvironment(),
                    config.getHost(),
                    config.getHttps(),
                    config.getBasicAuthEnabled(),
                    config.getBasicAuthUsername(),
                    null,
                    StringUtils.isNotBlank(config.getBasicAuthPasswordHash())
            );
        }

        public ApplicationServiceConfig.EnvironmentConfig toDomain() {
            ApplicationServiceConfig.EnvironmentConfig config = new ApplicationServiceConfig.EnvironmentConfig();
            config.setEnvironment(environment);
            config.setHost(host);
            config.setHttps(https);
            config.setBasicAuthEnabled(basicAuthEnabled);
            config.setBasicAuthUsername(basicAuthUsername);
            return config;
        }
    }

    public record ExpertConfig(
            String id,
            LocalDateTime createdTime,
            String namespace,
            String applicationName,
            List<ExpertEnvironmentConfig> environmentConfigs
    ) {
        public static ExpertConfig from(ApplicationExpertConfig config) {
            if (config == null) {
                return null;
            }
            return new ExpertConfig(
                    config.getId(),
                    config.getCreatedTime(),
                    config.getNamespace(),
                    config.getApplicationName(),
                    map(config.getEnvironmentConfigs(), ExpertEnvironmentConfig::from)
            );
        }

        public ApplicationExpertConfig toDomain() {
            ApplicationExpertConfig config = new ApplicationExpertConfig();
            config.setId(id);
            config.setCreatedTime(createdTime);
            config.setNamespace(namespace);
            config.setApplicationName(applicationName);
            config.setEnvironmentConfigs(map(environmentConfigs, ExpertEnvironmentConfig::toDomain));
            return config;
        }
    }

    public record ExpertEnvironmentConfig(
            String environment,
            String serviceAccountName,
            String priority,
            Boolean scheduledRestartEnabled,
            String scheduledRestartCron,
            List<String> nodeNames
    ) {
        public static ExpertEnvironmentConfig from(ApplicationExpertConfig.EnvironmentConfig config) {
            if (config == null) {
                return null;
            }
            return new ExpertEnvironmentConfig(
                    config.getEnvironment(),
                    config.getServiceAccountName(),
                    config.getPriority(),
                    config.isScheduledRestartEnabled(),
                    config.getScheduledRestartCron(),
                    config.getNodeNames());
        }

        public ApplicationExpertConfig.EnvironmentConfig toDomain() {
            ApplicationExpertConfig.EnvironmentConfig config = new ApplicationExpertConfig.EnvironmentConfig();
            config.setEnvironment(environment);
            config.setServiceAccountName(serviceAccountName);
            config.setPriority(priority);
            config.setScheduledRestartEnabled(Boolean.TRUE.equals(scheduledRestartEnabled));
            config.setScheduledRestartCron(scheduledRestartCron);
            config.setNodeNames(nodeNames);
            return config;
        }
    }

    private static <T, R> List<R> map(List<T> source, Function<T, R> mapper) {
        if (source == null) {
            return null;
        }
        return source.stream().map(mapper).toList();
    }
}
