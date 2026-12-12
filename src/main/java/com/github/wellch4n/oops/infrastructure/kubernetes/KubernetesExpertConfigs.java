package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.domain.application.ApplicationExpertConfig;
import com.github.wellch4n.oops.domain.application.ApplicationPriority;
import io.fabric8.kubernetes.api.model.PodSpec;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import java.util.List;
import java.util.Optional;
import org.apache.commons.lang3.StringUtils;

/**
 * Shared Fabric8 helper for extracting and normalizing the cluster-backed expert-config fields
 * ({@code serviceAccountName}, {@code priorityClassName}, and required hostname node affinity) from an application's
 * Kubernetes {@link StatefulSet}. Peer of {@link KubernetesRuntimeSpecs}.
 */
public final class KubernetesExpertConfigs {

    public record Snapshot(
            String serviceAccountName,
            boolean priorityManaged,
            String priority,
            boolean nodeNamesManaged,
            List<String> nodeNames
    ) {
    }

    private KubernetesExpertConfigs() {
    }

    public static Snapshot extract(StatefulSet statefulSet) {
        if (statefulSet == null
                || statefulSet.getSpec() == null
                || statefulSet.getSpec().getTemplate() == null
                || statefulSet.getSpec().getTemplate().getSpec() == null) {
            return null;
        }
        PodSpec podSpec = statefulSet.getSpec().getTemplate().getSpec();
        String rawServiceAccount = StringUtils.isNotBlank(podSpec.getServiceAccountName())
                ? podSpec.getServiceAccountName()
                : podSpec.getServiceAccount();
        String serviceAccountName = ApplicationExpertConfig.normalizeServiceAccountName(rawServiceAccount);

        Optional<ApplicationPriority> priority = ApplicationPriority.fromPriorityClassName(podSpec.getPriorityClassName());
        Optional<List<String>> nodeNames = KubernetesNodeAffinities.extractRequiredNodes(podSpec.getAffinity());

        return new Snapshot(
                serviceAccountName,
                priority.isPresent(),
                priority.map(Enum::name).orElse(null),
                nodeNames.isPresent(),
                nodeNames.orElse(null)
        );
    }
}
