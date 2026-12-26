package com.github.wellch4n.oops.domain.application;

import com.github.wellch4n.oops.domain.shared.BaseAggregateRoot;
import com.github.wellch4n.oops.domain.shared.ApplicationSourceType;
import com.github.wellch4n.oops.shared.exception.BizException;
import java.text.BreakIterator;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
public class Application extends BaseAggregateRoot {
    private static final int ICON_MAX_CODE_POINTS = 16;

    private String name;
    private String description;

    /**
     * Optional emoji. When blank the UI derives a mark from the application's name.
     */
    private String icon;

    private String namespace;
    private String owner;
    private ApplicationBuildConfig buildConfig;
    private ApplicationRuntimeSpec runtimeSpec;
    private ApplicationServiceConfig serviceConfig;
    private ApplicationExpertConfig expertConfig;
    private List<ApplicationEnvironment> environments;
    private List<ApplicationCollaborator> collaborators;

    public void placeInNamespace(String namespace) {
        this.namespace = namespace;
    }

    public void changeProfile(String description, String owner, String icon) {
        this.description = description;
        this.owner = owner;
        changeIcon(icon);
    }

    /**
     * Accepts a single emoji (either from the picker or custom input / OpenAPI), or clears the
     * icon when blank. Rejects plain text and multi-emoji sequences so the field stays a single
     * icon mark rather than a label.
     */
    public void changeIcon(String icon) {
        if (icon == null || icon.isBlank()) {
            this.icon = null;
            return;
        }
        String trimmed = icon.trim();
        if (!isSingleEmoji(trimmed)) {
            throw new BizException("Application icon must be a single emoji");
        }
        this.icon = trimmed;
    }

    private static boolean isSingleEmoji(String value) {
        int[] codePoints = value.codePoints().toArray();
        if (codePoints.length == 0 || codePoints.length > ICON_MAX_CODE_POINTS) {
            return false;
        }
        BreakIterator iterator = BreakIterator.getCharacterInstance(Locale.ROOT);
        iterator.setText(value);
        if (iterator.next() != value.length()) {
            return false;
        }
        if (codePoints.length == 2
                && isRegionalIndicator(codePoints[0])
                && isRegionalIndicator(codePoints[1])) {
            return true;
        }
        if ((codePoints.length == 2 && isKeycapBase(codePoints[0]) && codePoints[1] == 0x20E3)
                || (codePoints.length == 3
                && isKeycapBase(codePoints[0])
                && codePoints[1] == 0xFE0F
                && codePoints[2] == 0x20E3)) {
            return true;
        }
        boolean hasEmoji = false;
        for (int cp : codePoints) {
            if (Character.isEmoji(cp) && Character.isExtendedPictographic(cp)) {
                hasEmoji = true;
            } else if (!Character.isEmojiModifier(cp)
                    && cp != 0x200D
                    && cp != 0xFE0E
                    && cp != 0xFE0F
                    && !(cp >= 0xE0020 && cp <= 0xE007F)) {
                return false;
            }
        }
        return hasEmoji;
    }

    private static boolean isRegionalIndicator(int codePoint) {
        return codePoint >= 0x1F1E6 && codePoint <= 0x1F1FF;
    }

    private static boolean isKeycapBase(int codePoint) {
        return (codePoint >= '0' && codePoint <= '9') || codePoint == '#' || codePoint == '*';
    }

    public ApplicationSourceType sourceType() {
        return buildConfig != null && buildConfig.getSourceType() != null
                ? buildConfig.getSourceType()
                : ApplicationSourceType.GIT;
    }

    public void updateBuildConfig(
            ApplicationBuildConfig request,
            ApplicationBuildConfigPolicy buildConfigPolicy
    ) {
        ApplicationBuildConfig target = ensureBuildConfig();
        var dockerFileConfig = request.getDockerFileConfig();
        ApplicationSourceType sourceType = buildConfigPolicy.normalizeSourceType(request.getSourceType());
        String repository = request.repository();
        String image = request.image();
        buildConfigPolicy.validate(
                sourceType,
                repository,
                image,
                dockerFileConfig != null ? dockerFileConfig.getType() : null,
                dockerFileConfig != null ? dockerFileConfig.getContent() : null);
        // Validate and merge before mutating target: a BizException must not leave the
        // aggregate half-updated in memory (source type already switched, variables rejected).
        List<ApplicationBuildConfig.EnvironmentConfig> mergedEnvironmentConfigs = null;
        boolean replaceEnvironmentConfigs = sourceType != ApplicationSourceType.IMAGE
                && request.getEnvironmentConfigs() != null;
        if (replaceEnvironmentConfigs) {
            mergedEnvironmentConfigs = mergeBuildEnvironmentConfigs(
                    target, request.getEnvironmentConfigs(), buildConfigPolicy);
        }
        target.setSourceType(sourceType);
        target.setSourceConfig(buildConfigPolicy.buildSourceConfig(sourceType, repository, image));
        if (sourceType == ApplicationSourceType.IMAGE) {
            // Nothing is built, so a Dockerfile, build image or build command would be dead configuration
            // that the editor hides — drop it rather than carry it around invisibly.
            target.setDockerFileConfig(null);
            target.setBuildImage(null);
            target.setEnvironmentConfigs(null);
        } else {
            target.setDockerFileConfig(dockerFileConfig);
            target.setBuildImage(request.getBuildImage());
            // The editor always sends the full list; an OpenAPI caller that leaves the field out
            // (the CLI's `app build set` without --build-command) is not asking to clear the
            // per-environment build commands, so absent means unchanged.
            if (replaceEnvironmentConfigs) {
                target.setEnvironmentConfigs(mergedEnvironmentConfigs);
            }
        }
    }

    /**
     * The same "absent means unchanged" one level down: a caller that lists an environment without
     * its build variables (a CLI that predates them setting a build command) keeps the stored ones,
     * and only an explicit list — empty included — replaces them.
     */
    private static List<ApplicationBuildConfig.EnvironmentConfig> mergeBuildEnvironmentConfigs(
            ApplicationBuildConfig stored,
            List<ApplicationBuildConfig.EnvironmentConfig> requested,
            ApplicationBuildConfigPolicy buildConfigPolicy
    ) {
        List<ApplicationBuildConfig.EnvironmentConfig> merged = new ArrayList<>();
        Set<String> environments = new HashSet<>();
        for (ApplicationBuildConfig.EnvironmentConfig config : requested) {
            if (config == null) {
                continue;
            }
            String environment = config.getEnvironment();
            if (!environments.add(environment)) {
                throw new BizException("Duplicate environment '" + environment + "' in build environment configs");
            }
            ApplicationBuildConfig.EnvironmentConfig copy = new ApplicationBuildConfig.EnvironmentConfig();
            copy.setEnvironment(environment);
            copy.setBuildCommand(config.getBuildCommand());
            copy.setBuildVariables(config.getBuildVariables() != null
                    ? buildConfigPolicy.normalizeBuildVariables(environment, config.getBuildVariables())
                    : stored.buildVariablesOf(environment));
            merged.add(copy);
        }
        return merged;
    }

    public void updateRuntimeSpec(
            ApplicationRuntimeSpec request,
            HealthCheckPolicy healthCheckPolicy
    ) {
        ApplicationRuntimeSpec target = ensureRuntimeSpec();
        target.setEnvironmentConfigs(request.getEnvironmentConfigs() != null
                ? request.getEnvironmentConfigs()
                : Collections.emptyList());
        target.setHealthCheck(normalizeHealthCheck(request.getHealthCheck(), healthCheckPolicy));
    }

    public void bindEnvironments(List<ApplicationEnvironment> configs) {
        this.environments = configs == null ? Collections.emptyList() : configs;
        this.environments.forEach(config -> {
            config.setId(null);
            config.setNamespace(namespace);
            config.setApplicationName(name);
        });
    }

    public void changeCollaborators(List<String> userIds) {
        List<String> normalized = userIds == null ? Collections.emptyList() : userIds.stream()
                .filter(userId -> userId != null && !userId.isBlank())
                .filter(userId -> !userId.equals(owner))
                .distinct()
                .toList();
        this.collaborators = normalized.stream().map(userId -> {
            ApplicationCollaborator collaborator = new ApplicationCollaborator();
            collaborator.setNamespace(namespace);
            collaborator.setApplicationName(name);
            collaborator.setUserId(userId);
            return collaborator;
        }).toList();
    }

    public List<String> collaboratorUserIds() {
        if (collaborators == null) {
            return Collections.emptyList();
        }
        return collaborators.stream()
                .map(ApplicationCollaborator::getUserId)
                .filter(userId -> userId != null && !userId.isBlank())
                .toList();
    }

    public void updateServiceConfig(ApplicationServiceConfig request) {
        ApplicationServiceConfig target = ensureServiceConfig();
        target.setPort(request.getPort());
        target.setInternalPorts(request.getInternalPorts());
        target.setEnvironmentConfigs(request.getEnvironmentConfigs());
    }

    public void updateExpertEnvironmentConfigs(List<ApplicationExpertConfig.EnvironmentConfig> configs) {
        ensureExpertConfig().setEnvironmentConfigs(configs != null ? configs : Collections.emptyList());
    }

    public List<ApplicationExpertConfig.EnvironmentConfig> expertEnvironmentConfigs() {
        if (expertConfig == null || expertConfig.getEnvironmentConfigs() == null) {
            return Collections.emptyList();
        }
        return expertConfig.getEnvironmentConfigs();
    }

    public ApplicationExpertConfig expertConfigOrDefault() {
        ApplicationExpertConfig target = expertConfig != null ? expertConfig : new ApplicationExpertConfig();
        target.setNamespace(namespace);
        target.setApplicationName(name);
        if (target.getEnvironmentConfigs() == null) {
            target.setEnvironmentConfigs(Collections.emptyList());
        }
        return target;
    }

    public ApplicationExpertConfig.EnvironmentConfig expertEnvironmentConfigOrDefault(String environmentName) {
        return expertEnvironmentConfigs().stream()
                .filter(config -> environmentName != null && environmentName.equals(config.getEnvironment()))
                .findFirst()
                .orElseGet(ApplicationExpertConfig.EnvironmentConfig::new);
    }

    public List<ApplicationRuntimeSpec.EnvironmentConfig> runtimeEnvironmentConfigs() {
        if (runtimeSpec == null || runtimeSpec.getEnvironmentConfigs() == null) {
            return Collections.emptyList();
        }
        return runtimeSpec.getEnvironmentConfigs();
    }

    public ApplicationRuntimeSpec runtimeSpecOrDefault(HealthCheckPolicy healthCheckPolicy) {
        ApplicationRuntimeSpec target = runtimeSpec != null ? runtimeSpec : new ApplicationRuntimeSpec();
        target.setNamespace(namespace);
        target.setApplicationName(name);
        if (target.getEnvironmentConfigs() == null) {
            target.setEnvironmentConfigs(Collections.emptyList());
        }
        target.setHealthCheck(normalizeHealthCheck(target.getHealthCheck(), healthCheckPolicy));
        return target;
    }

    public ApplicationRuntimeSpec.EnvironmentConfig runtimeEnvironmentConfigOrDefault(String environmentName) {
        return runtimeEnvironmentConfigs().stream()
                .filter(config -> environmentName != null && environmentName.equals(config.getEnvironment()))
                .findFirst()
                .orElseGet(ApplicationRuntimeSpec.EnvironmentConfig::new);
    }

    public ApplicationResourceAllocation resourceAllocationFor(String environmentName) {
        return runtimeSpec != null
                ? runtimeSpec.allocationFor(environmentName)
                : ApplicationResourceAllocation.UNCONFIGURED;
    }

    public ApplicationRuntimeSpec.HealthCheck healthCheckOrDefault() {
        return runtimeSpec != null && runtimeSpec.getHealthCheck() != null
                ? runtimeSpec.getHealthCheck()
                : new ApplicationRuntimeSpec.HealthCheck();
    }

    public ApplicationServiceConfig serviceConfigOrDefault() {
        ApplicationServiceConfig target = serviceConfig != null ? serviceConfig : new ApplicationServiceConfig();
        target.setNamespace(namespace);
        target.setApplicationName(name);
        if (target.getEnvironmentConfigs() == null) {
            target.setEnvironmentConfigs(Collections.emptyList());
        }
        return target;
    }

    private ApplicationBuildConfig ensureBuildConfig() {
        if (buildConfig == null) {
            buildConfig = new ApplicationBuildConfig();
            buildConfig.setNamespace(namespace);
            buildConfig.setApplicationName(name);
        }
        return buildConfig;
    }

    private ApplicationRuntimeSpec ensureRuntimeSpec() {
        if (runtimeSpec == null) {
            runtimeSpec = new ApplicationRuntimeSpec();
            runtimeSpec.setNamespace(namespace);
            runtimeSpec.setApplicationName(name);
        }
        return runtimeSpec;
    }

    private ApplicationServiceConfig ensureServiceConfig() {
        if (serviceConfig == null) {
            serviceConfig = new ApplicationServiceConfig();
            serviceConfig.setNamespace(namespace);
            serviceConfig.setApplicationName(name);
        }
        return serviceConfig;
    }

    private ApplicationExpertConfig ensureExpertConfig() {
        if (expertConfig == null) {
            expertConfig = new ApplicationExpertConfig();
            expertConfig.setNamespace(namespace);
            expertConfig.setApplicationName(name);
        }
        return expertConfig;
    }

    private ApplicationRuntimeSpec.HealthCheck normalizeHealthCheck(
            ApplicationRuntimeSpec.HealthCheck healthCheck,
            HealthCheckPolicy healthCheckPolicy
    ) {
        return healthCheckPolicy.normalize(healthCheck);
    }
}
