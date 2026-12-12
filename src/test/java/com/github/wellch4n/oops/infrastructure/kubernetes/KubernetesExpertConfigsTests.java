package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;

import io.fabric8.kubernetes.api.model.Affinity;
import io.fabric8.kubernetes.api.model.AffinityBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetBuilder;
import java.util.List;
import org.junit.jupiter.api.Test;

class KubernetesExpertConfigsTests {

    @Test
    void extractsNormalizedServiceAccountPriorityAndHostnameNodes() {
        StatefulSet sts = new StatefulSetBuilder()
                .withNewMetadata().withName("shop").endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .withServiceAccountName("app-sa")
                            .withPriorityClassName("oops-high-priority")
                            .withAffinity(KubernetesNodeAffinities.requireNodes(List.of("node-b", "node-a", "node-b")))
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        KubernetesExpertConfigs.Snapshot snapshot = KubernetesExpertConfigs.extract(sts);

        assertThat(snapshot).isEqualTo(new KubernetesExpertConfigs.Snapshot(
                "app-sa",
                true,
                "HIGH",
                true,
                List.of("node-a", "node-b")
        ));
    }

    @Test
    void collapsesDefaultServiceAccountAndBlankPriorityAndNoAffinity() {
        StatefulSet sts = new StatefulSetBuilder()
                .withNewMetadata().withName("shop").endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .withServiceAccountName("default")
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        KubernetesExpertConfigs.Snapshot snapshot = KubernetesExpertConfigs.extract(sts);

        assertThat(snapshot).isEqualTo(new KubernetesExpertConfigs.Snapshot(
                null,
                true,
                "NORMAL",
                true,
                List.of()
        ));
    }

    @Test
    void fallsBackToLegacyServiceAccountField() {
        StatefulSet sts = new StatefulSetBuilder()
                .withNewMetadata().withName("shop").endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .withServiceAccount("legacy-sa")
                            .withPriorityClassName("oops-low-priority")
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        KubernetesExpertConfigs.Snapshot snapshot = KubernetesExpertConfigs.extract(sts);

        assertThat(snapshot.serviceAccountName()).isEqualTo("legacy-sa");
        assertThat(snapshot.priorityManaged()).isTrue();
        assertThat(snapshot.priority()).isEqualTo("LOW");
    }

    @Test
    void marksCustomPriorityClassAndComplexNodeAffinityAsUnmanaged() {
        Affinity complexAffinity = new AffinityBuilder()
                .withNewNodeAffinity()
                    .withNewRequiredDuringSchedulingIgnoredDuringExecution()
                        .addNewNodeSelectorTerm()
                            .addNewMatchExpression()
                                .withKey("topology.kubernetes.io/zone")
                                .withOperator("In")
                                .withValues("zone-a")
                            .endMatchExpression()
                        .endNodeSelectorTerm()
                    .endRequiredDuringSchedulingIgnoredDuringExecution()
                .endNodeAffinity()
                .build();

        StatefulSet sts = new StatefulSetBuilder()
                .withNewMetadata().withName("shop").endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .withPriorityClassName("system-cluster-critical")
                            .withAffinity(complexAffinity)
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        KubernetesExpertConfigs.Snapshot snapshot = KubernetesExpertConfigs.extract(sts);

        assertThat(snapshot.priorityManaged()).isFalse();
        assertThat(snapshot.priority()).isNull();
        assertThat(snapshot.nodeNamesManaged()).isFalse();
        assertThat(snapshot.nodeNames()).isNull();
    }

    @Test
    void trimForCacheDropsPodAntiAffinityAndPreferredTermsWhileKeepingRequiredNodeAffinity() {
        Affinity full = new AffinityBuilder()
                .withNewNodeAffinity()
                    .withNewRequiredDuringSchedulingIgnoredDuringExecution()
                        .addNewNodeSelectorTerm()
                            .addNewMatchExpression()
                                .withKey(KubernetesNodeAffinities.HOSTNAME_LABEL)
                                .withOperator("In")
                                .withValues("node-1")
                            .endMatchExpression()
                        .endNodeSelectorTerm()
                    .endRequiredDuringSchedulingIgnoredDuringExecution()
                    .addNewPreferredDuringSchedulingIgnoredDuringExecution()
                        .withWeight(10)
                        .withNewPreference()
                            .addNewMatchExpression()
                                .withKey("disktype")
                                .withOperator("In")
                                .withValues("ssd")
                            .endMatchExpression()
                        .endPreference()
                    .endPreferredDuringSchedulingIgnoredDuringExecution()
                .endNodeAffinity()
                .withNewPodAntiAffinity()
                    .addNewRequiredDuringSchedulingIgnoredDuringExecution()
                        .withTopologyKey(KubernetesNodeAffinities.HOSTNAME_LABEL)
                    .endRequiredDuringSchedulingIgnoredDuringExecution()
                .endPodAntiAffinity()
                .build();

        Affinity trimmed = KubernetesNodeAffinities.trimForCache(full);

        assertThat(trimmed).isNotNull();
        assertThat(trimmed.getPodAntiAffinity()).isNull();
        assertThat(trimmed.getNodeAffinity().getPreferredDuringSchedulingIgnoredDuringExecution()).isEmpty();
        assertThat(KubernetesNodeAffinities.extractRequiredNodes(trimmed)).contains(List.of("node-1"));
    }
}
