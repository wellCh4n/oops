package com.github.wellch4n.oops.domain.application;

import com.github.wellch4n.oops.domain.shared.BaseDomainObject;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Objects;
import lombok.Data;
import lombok.EqualsAndHashCode;
import org.apache.commons.lang3.StringUtils;

@Data
@EqualsAndHashCode(callSuper = true)
public class ApplicationExpertConfig extends BaseDomainObject {

    public static final String DEFAULT_SERVICE_ACCOUNT = "default";

    private String namespace;
    private String applicationName;
    private List<EnvironmentConfig> environmentConfigs;

    public List<EnvironmentConfig> copyEnvironmentConfigs() {
        if (environmentConfigs == null || environmentConfigs.isEmpty()) {
            return Collections.emptyList();
        }
        return environmentConfigs.stream()
                .filter(Objects::nonNull)
                .map(EnvironmentConfig::copy)
                .toList();
    }

    /**
     * Normalizes a ServiceAccount name for semantic comparison: blank and {@code "default"} both represent the
     * namespace's default ServiceAccount and collapse to {@code null}.
     */
    public static String normalizeServiceAccountName(String serviceAccountName) {
        String trimmed = StringUtils.trimToNull(serviceAccountName);
        if (trimmed == null || DEFAULT_SERVICE_ACCOUNT.equals(trimmed)) {
            return null;
        }
        return trimmed;
    }

    /**
     * Normalizes a node-name list for semantic comparison: null and empty both collapse to an empty list
     * (no node constraint), and duplicates/ordering are ignored.
     */
    public static List<String> normalizeNodeNames(List<String> nodeNames) {
        if (nodeNames == null || nodeNames.isEmpty()) {
            return Collections.emptyList();
        }
        return nodeNames.stream()
                .filter(StringUtils::isNotBlank)
                .map(String::trim)
                .distinct()
                .sorted()
                .toList();
    }

    /**
     * Reconciles one environment's live cluster expert config ({@code serviceAccountName}, OOPS-managed
     * {@code priority}, and OOPS-managed {@code nodeNames}) into {@link #environmentConfigs}, leaving other
     * environments and OOPS-only fields ({@code scheduledRestartEnabled}, {@code scheduledRestartCron}) untouched.
     *
     * <p>When {@code priorityManaged} or {@code nodeNamesManaged} is {@code false} (for example, the cluster uses a
     * custom non-OOPS PriorityClass or a complex nodeAffinity rule), that field is skipped rather than overwritten.
     *
     * @return {@code true} when at least one field differed semantically and was updated; {@code false} when already
     * in sync.
     */
    public boolean syncEnvironmentConfig(
            String environment,
            String serviceAccountName,
            boolean priorityManaged,
            String priority,
            boolean nodeNamesManaged,
            List<String> nodeNames
    ) {
        String normalizedSa = normalizeServiceAccountName(serviceAccountName);
        ApplicationPriority incomingPriority = priorityManaged ? ApplicationPriority.fromValue(priority) : null;
        List<String> normalizedNodes = nodeNamesManaged ? normalizeNodeNames(nodeNames) : null;

        List<EnvironmentConfig> configs = environmentConfigs != null
                ? new ArrayList<>(environmentConfigs)
                : new ArrayList<>();

        EnvironmentConfig existing = configs.stream()
                .filter(config -> config != null && Objects.equals(environment, config.getEnvironment()))
                .findFirst()
                .orElse(null);

        if (existing != null) {
            boolean saSame = Objects.equals(normalizeServiceAccountName(existing.getServiceAccountName()), normalizedSa);
            boolean prioritySame = !priorityManaged
                    || ApplicationPriority.fromValue(existing.getPriority()) == incomingPriority;
            boolean nodesSame = !nodeNamesManaged
                    || Objects.equals(normalizeNodeNames(existing.getNodeNames()), normalizedNodes);

            if (saSame && prioritySame && nodesSame) {
                return false;
            }
            if (!saSame) {
                existing.setServiceAccountName(normalizedSa);
            }
            if (!prioritySame) {
                existing.setPriority(incomingPriority.name());
            }
            if (!nodesSame) {
                existing.setNodeNames(normalizedNodes);
            }
        } else {
            boolean hasCustomSa = normalizedSa != null;
            boolean hasCustomPriority = priorityManaged && incomingPriority != ApplicationPriority.NORMAL;
            boolean hasCustomNodes = nodeNamesManaged && !normalizedNodes.isEmpty();
            if (!hasCustomSa && !hasCustomPriority && !hasCustomNodes) {
                return false;
            }
            EnvironmentConfig added = new EnvironmentConfig();
            added.setEnvironment(environment);
            added.setServiceAccountName(normalizedSa);
            added.setPriority((priorityManaged ? incomingPriority : ApplicationPriority.NORMAL).name());
            added.setNodeNames(nodeNamesManaged ? normalizedNodes : Collections.emptyList());
            configs.add(added);
        }

        this.environmentConfigs = configs;
        return true;
    }

    @Data
    public static class EnvironmentConfig {
        private String environment;
        private String serviceAccountName;
        private String priority;
        private boolean scheduledRestartEnabled;
        private String scheduledRestartCron;
        private List<String> nodeNames;

        public EnvironmentConfig copy() {
            EnvironmentConfig copy = new EnvironmentConfig();
            copy.setEnvironment(environment);
            copy.setServiceAccountName(serviceAccountName);
            copy.setPriority(priority);
            copy.setScheduledRestartEnabled(scheduledRestartEnabled);
            copy.setScheduledRestartCron(scheduledRestartCron);
            copy.setNodeNames(nodeNames != null ? new ArrayList<>(nodeNames) : null);
            return copy;
        }
    }
}
