package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;

import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.ResourceRequirements;
import io.fabric8.kubernetes.api.model.ResourceRequirementsBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetBuilder;
import java.util.Map;
import org.junit.jupiter.api.Test;

class KubernetesRuntimeSpecsTests {

    @Test
    void formatsCpuQuantitiesAsCoreDecimals() {
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(null)).isNull();
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(new Quantity("500m"))).isEqualTo("0.5");
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(new Quantity("1000m"))).isEqualTo("1");
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(new Quantity("2"))).isEqualTo("2");
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(new Quantity("1500m"))).isEqualTo("1.5");
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(new Quantity("250m"))).isEqualTo("0.25");
        assertThat(KubernetesRuntimeSpecs.formatCpuCores(new Quantity("0"))).isEqualTo("0");
    }

    @Test
    void formatsMemoryQuantitiesAsPlainMib() {
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(null)).isNull();
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(new Quantity("512Mi"))).isEqualTo("512");
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(new Quantity("1Gi"))).isEqualTo("1024");
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(new Quantity("1.5Gi"))).isEqualTo("1536");
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(new Quantity("500M"))).isEqualTo("477");
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(new Quantity("512Ki"))).isEqualTo("1");
        assertThat(KubernetesRuntimeSpecs.formatMemoryMi(new Quantity("0"))).isEqualTo("0");
    }

    @Test
    void buildsResourcesForDeployAndReturnsNullWhenUnset() {
        ApplicationRuntimeSpec.EnvironmentConfig empty = new ApplicationRuntimeSpec.EnvironmentConfig();
        assertThat(KubernetesRuntimeSpecs.buildResources(empty)).isNull();

        ApplicationRuntimeSpec.EnvironmentConfig config = new ApplicationRuntimeSpec.EnvironmentConfig();
        config.setCpuRequest("0.5");
        config.setCpuLimit("2");
        config.setMemoryRequest("512");
        config.setMemoryLimit("1024");

        ResourceRequirements built = KubernetesRuntimeSpecs.buildResources(config);
        assertThat(built).isNotNull();
        assertThat(built.getRequests()).containsEntry("cpu", new Quantity("0.5"))
                .containsEntry("memory", new Quantity("512Mi"));
        assertThat(built.getLimits()).containsEntry("cpu", new Quantity("2"))
                .containsEntry("memory", new Quantity("1024Mi"));
    }

    @Test
    void extractsMainContainerAndIgnoresSidecarResources() {
        StatefulSet sts = new StatefulSetBuilder()
                .withNewMetadata().withNamespace("team").withName("shop").endMetadata()
                .withNewSpec()
                    .withReplicas(3)
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewContainer()
                                .withName("envoy-sidecar")
                                .withNewResources()
                                    .addToRequests("cpu", new Quantity("100m"))
                                    .addToLimits("memory", new Quantity("128Mi"))
                                .endResources()
                            .endContainer()
                            .addNewContainer()
                                .withName("shop")
                                .withNewResources()
                                    .addToRequests("cpu", new Quantity("500m"))
                                    .addToRequests("memory", new Quantity("512Mi"))
                                    .addToLimits("cpu", new Quantity("2"))
                                    .addToLimits("memory", new Quantity("1Gi"))
                                .endResources()
                            .endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        KubernetesRuntimeSpecs.Snapshot snapshot = KubernetesRuntimeSpecs.extract(sts);
        assertThat(snapshot).isEqualTo(new KubernetesRuntimeSpecs.Snapshot(3, "0.5", "2", "512", "1024"));
    }

    @Test
    void trimsCpuAndMemoryAndComparesSemantically() {
        ResourceRequirements raw = new ResourceRequirementsBuilder()
                .withRequests(Map.of(
                        "cpu", new Quantity("500m"),
                        "memory", new Quantity("1024Mi"),
                        "nvidia.com/gpu", new Quantity("1")))
                .withLimits(Map.of(
                        "cpu", new Quantity("1000m"),
                        "memory", new Quantity("1Gi"),
                        "ephemeral-storage", new Quantity("2Gi")))
                .build();

        ResourceRequirements trimmed = KubernetesRuntimeSpecs.trimCpuAndMemory(raw);
        assertThat(trimmed.getRequests()).containsOnlyKeys("cpu", "memory");
        assertThat(trimmed.getLimits()).containsOnlyKeys("cpu", "memory");

        ResourceRequirements equivalent = new ResourceRequirementsBuilder()
                .withRequests(Map.of("cpu", new Quantity("0.5"), "memory", new Quantity("1Gi")))
                .withLimits(Map.of("cpu", new Quantity("1"), "memory", new Quantity("1024Mi")))
                .build();
        assertThat(KubernetesRuntimeSpecs.sameCpuAndMemory(raw, equivalent)).isTrue();
    }
}
