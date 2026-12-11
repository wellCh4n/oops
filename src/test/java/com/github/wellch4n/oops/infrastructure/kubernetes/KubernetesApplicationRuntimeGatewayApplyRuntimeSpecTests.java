package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodListBuilder;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSetList;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.dsl.AppsAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.FilterWatchListDeletable;
import io.fabric8.kubernetes.client.dsl.MixedOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.PodResource;
import io.fabric8.kubernetes.client.dsl.RollableScalableResource;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.UnaryOperator;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class KubernetesApplicationRuntimeGatewayApplyRuntimeSpecTests {

    private KubernetesClientPool clientPool;
    private KubernetesClient client;
    private RollableScalableResource<StatefulSet> statefulSetResource;
    private MixedOperation<Pod, PodList, PodResource> podsOp;
    private NonNamespaceOperation<Pod, PodList, PodResource> nsPodsOp;
    private FilterWatchListDeletable<Pod, PodList, PodResource> labeledPodsOp;
    private KubernetesApplicationRuntimeGateway gateway;
    private Environment environment;

    @SuppressWarnings("unchecked")
    @BeforeEach
    void setUp() {
        clientPool = mock(KubernetesClientPool.class);
        client = mock(KubernetesClient.class);
        AppsAPIGroupDSL apps = mock(AppsAPIGroupDSL.class);
        MixedOperation<StatefulSet, StatefulSetList, RollableScalableResource<StatefulSet>> stsOp = mock(MixedOperation.class);
        NonNamespaceOperation<StatefulSet, StatefulSetList, RollableScalableResource<StatefulSet>> nsStsOp = mock(NonNamespaceOperation.class);
        statefulSetResource = mock(RollableScalableResource.class);

        podsOp = mock(MixedOperation.class);
        nsPodsOp = mock(NonNamespaceOperation.class);
        labeledPodsOp = mock(FilterWatchListDeletable.class);

        when(clientPool.get(any())).thenReturn(client);
        when(client.apps()).thenReturn(apps);
        when(apps.statefulSets()).thenReturn(stsOp);
        when(stsOp.inNamespace("team")).thenReturn(nsStsOp);
        when(nsStsOp.withName("shop")).thenReturn(statefulSetResource);

        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inNamespace("team")).thenReturn(nsPodsOp);
        when(nsPodsOp.withLabels(anyMap())).thenReturn(labeledPodsOp);
        when(labeledPodsOp.list()).thenReturn(new PodListBuilder().build());

        gateway = new KubernetesApplicationRuntimeGateway(clientPool);
        environment = new Environment();
        environment.setName("prod");
        environment.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s", "tok"));
    }

    @Test
    @SuppressWarnings("unchecked")
    void updatesReplicasAndMainContainerResourcesInSingleEditAndPreservesSidecarAndExtendedResources() {
        StatefulSet live = new StatefulSetBuilder()
                .withNewMetadata().withNamespace("team").withName("shop").endMetadata()
                .withNewSpec()
                    .withReplicas(1)
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewContainer()
                                .withName("envoy")
                                .withNewResources()
                                    .addToLimits("memory", new Quantity("128Mi"))
                                .endResources()
                            .endContainer()
                            .addNewContainer()
                                .withName("shop")
                                .withNewResources()
                                    .addToRequests("cpu", new Quantity("250m"))
                                    .addToRequests("ephemeral-storage", new Quantity("1Gi"))
                                    .addToLimits("memory", new Quantity("512Mi"))
                                .endResources()
                            .endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        AtomicReference<StatefulSet> editedRef = new AtomicReference<>();
        when(statefulSetResource.get()).thenReturn(live);
        when(statefulSetResource.edit(any(UnaryOperator.class))).thenAnswer(invocation -> {
            UnaryOperator<StatefulSet> fn = invocation.getArgument(0);
            StatefulSet edited = fn.apply(live);
            editedRef.set(edited);
            return edited;
        });

        ApplicationRuntimeSpec.EnvironmentConfig spec = new ApplicationRuntimeSpec.EnvironmentConfig();
        spec.setEnvironment("prod");
        spec.setReplicas(3);
        spec.setCpuRequest("0.5");
        spec.setCpuLimit("2");
        spec.setMemoryRequest("512");
        spec.setMemoryLimit("1024");

        gateway.applyRuntimeSpec(environment, "team", "shop", spec);

        // Single edit, never separate scale()
        verify(statefulSetResource, never()).scale(any(Integer.class));
        verify(statefulSetResource, times(1)).edit(any(UnaryOperator.class));
        // Resources changed -> RolloutUnsticker inspected pods
        verify(labeledPodsOp, times(1)).list();

        StatefulSet edited = editedRef.get();
        assertThat(edited.getSpec().getReplicas()).isEqualTo(3);

        var containers = edited.getSpec().getTemplate().getSpec().getContainers();
        // Sidecar untouched
        assertThat(containers.get(0).getResources().getLimits().get("memory")).isEqualTo(new Quantity("128Mi"));
        // Main container updated while keeping ephemeral-storage
        var mainResources = containers.get(1).getResources();
        assertThat(mainResources.getRequests().get("cpu")).isEqualTo(new Quantity("0.5"));
        assertThat(mainResources.getRequests().get("memory")).isEqualTo(new Quantity("512Mi"));
        assertThat(mainResources.getRequests().get("ephemeral-storage")).isEqualTo(new Quantity("1Gi"));
        assertThat(mainResources.getLimits().get("cpu")).isEqualTo(new Quantity("2"));
        assertThat(mainResources.getLimits().get("memory")).isEqualTo(new Quantity("1024Mi"));
    }

    @Test
    @SuppressWarnings("unchecked")
    void scalingReplicasOnlyDoesNotInvokeRolloutUnsticker() {
        StatefulSet live = new StatefulSetBuilder()
                .withNewMetadata().withNamespace("team").withName("shop").endMetadata()
                .withNewSpec()
                    .withReplicas(1)
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewContainer()
                                .withName("shop")
                                .withNewResources()
                                    .addToRequests("cpu", new Quantity("500m"))
                                    .addToLimits("memory", new Quantity("1Gi"))
                                .endResources()
                            .endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        when(statefulSetResource.get()).thenReturn(live);
        when(statefulSetResource.edit(any(UnaryOperator.class))).thenAnswer(invocation -> {
            UnaryOperator<StatefulSet> fn = invocation.getArgument(0);
            return fn.apply(live);
        });

        ApplicationRuntimeSpec.EnvironmentConfig spec = new ApplicationRuntimeSpec.EnvironmentConfig();
        spec.setEnvironment("prod");
        spec.setReplicas(4);
        spec.setCpuRequest("0.5");
        spec.setMemoryLimit("1024");

        gateway.applyRuntimeSpec(environment, "team", "shop", spec);

        assertThat(live.getSpec().getReplicas()).isEqualTo(4);
        verify(labeledPodsOp, never()).list();
    }

    @Test
    @SuppressWarnings("unchecked")
    void clearingAllResourceFieldsRemovesContainerResourcesAndUnsticksRollout() {
        StatefulSet live = new StatefulSetBuilder()
                .withNewMetadata().withNamespace("team").withName("shop").endMetadata()
                .withNewSpec()
                    .withReplicas(2)
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewContainer()
                                .withName("shop")
                                .withNewResources()
                                    .addToLimits("memory", new Quantity("512Mi"))
                                .endResources()
                            .endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        when(statefulSetResource.get()).thenReturn(live);
        when(statefulSetResource.edit(any(UnaryOperator.class))).thenAnswer(invocation -> {
            UnaryOperator<StatefulSet> fn = invocation.getArgument(0);
            return fn.apply(live);
        });

        ApplicationRuntimeSpec.EnvironmentConfig spec = new ApplicationRuntimeSpec.EnvironmentConfig();
        spec.setEnvironment("prod");
        spec.setReplicas(2);

        gateway.applyRuntimeSpec(environment, "team", "shop", spec);

        assertThat(live.getSpec().getTemplate().getSpec().getContainers().getFirst().getResources()).isNull();
        verify(labeledPodsOp, times(1)).list();
    }
}
