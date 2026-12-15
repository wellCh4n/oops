package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyMap;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.DeploymentHealth;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.delivery.RolloutProgress;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.delivery.WorkloadBaseline;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.GenericKubernetesResource;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodListBuilder;
import io.fabric8.kubernetes.api.model.apps.ControllerRevision;
import io.fabric8.kubernetes.api.model.apps.ControllerRevisionBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSetList;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.dsl.AppsAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.FilterWatchListDeletable;
import io.fabric8.kubernetes.client.dsl.MixedOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.PodResource;
import io.fabric8.kubernetes.client.dsl.Resource;
import io.fabric8.kubernetes.client.dsl.RollableScalableResource;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.UnaryOperator;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class KubernetesCanaryRolloutGatewayTests {

    private RollableScalableResource<StatefulSet> statefulSetResource;
    private FilterWatchListDeletable<Pod, PodList, PodResource> labeledPodsOp;
    private Resource<ControllerRevision> controllerRevisionResource;
    private KubernetesApplicationRuntimeGateway gateway;
    private Environment environment;

    @SuppressWarnings("unchecked")
    @BeforeEach
    void setUp() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesClient client = mock(KubernetesClient.class);
        AppsAPIGroupDSL apps = mock(AppsAPIGroupDSL.class);
        MixedOperation<StatefulSet, StatefulSetList, RollableScalableResource<StatefulSet>> stsOp = mock(MixedOperation.class);
        NonNamespaceOperation<StatefulSet, StatefulSetList, RollableScalableResource<StatefulSet>> nsStsOp = mock(NonNamespaceOperation.class);
        statefulSetResource = mock(RollableScalableResource.class);

        MixedOperation<Pod, PodList, PodResource> podsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Pod, PodList, PodResource> nsPodsOp = mock(NonNamespaceOperation.class);
        labeledPodsOp = mock(FilterWatchListDeletable.class);

        MixedOperation<ControllerRevision, ?, Resource<ControllerRevision>> revOp = mock(MixedOperation.class);
        NonNamespaceOperation<ControllerRevision, ?, Resource<ControllerRevision>> nsRevOp = mock(NonNamespaceOperation.class);
        controllerRevisionResource = mock(Resource.class);

        when(clientPool.get(any())).thenReturn(client);
        when(client.apps()).thenReturn(apps);
        when(apps.statefulSets()).thenReturn(stsOp);
        when(stsOp.inNamespace("team")).thenReturn(nsStsOp);
        when(nsStsOp.withName("shop")).thenReturn(statefulSetResource);

        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inNamespace("team")).thenReturn(nsPodsOp);
        when(nsPodsOp.withLabel(anyString(), anyString())).thenReturn(labeledPodsOp);
        when(nsPodsOp.withLabels(anyMap())).thenReturn(labeledPodsOp);
        when(labeledPodsOp.withLabel(anyString(), anyString())).thenReturn(labeledPodsOp);

        when(client.resources(ControllerRevision.class)).thenReturn((MixedOperation) revOp);
        when(revOp.inNamespace("team")).thenReturn((NonNamespaceOperation) nsRevOp);
        when(nsRevOp.withName("shop-v1")).thenReturn(controllerRevisionResource);

        gateway = new KubernetesApplicationRuntimeGateway(clientPool);
        environment = new Environment();
        environment.setName("prod");
        environment.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s", "tok"));
    }

    private Pod readyPod(String name, String revision) {
        return new PodBuilder()
                .withNewMetadata()
                    .withNamespace("team")
                    .withName(name)
                    .withLabels(Map.of("controller-revision-hash", revision))
                .endMetadata()
                .withNewStatus()
                    .withPhase("Running")
                    .addNewCondition().withType("Ready").withStatus("True").endCondition()
                .endStatus()
                .build();
    }

    private StatefulSet canaryStatefulSet(int replicas, int partition, String currentRev, String updateRev) {
        return new StatefulSetBuilder()
                .withNewMetadata().withNamespace("team").withName("shop").withUid("sts-uid-1").withGeneration(2L).endMetadata()
                .withNewSpec()
                    .withReplicas(replicas)
                    .withNewUpdateStrategy()
                        .withType("RollingUpdate")
                        .withNewRollingUpdate().withPartition(partition).endRollingUpdate()
                    .endUpdateStrategy()
                    .withNewTemplate()
                        .withNewSpec()
                            .withServiceAccountName("new-sa")
                            .addNewContainer().withName("shop").withImage("img:v2").endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .withNewStatus()
                    .withObservedGeneration(2L)
                    .withReadyReplicas(replicas)
                    .withUpdatedReplicas(replicas - partition)
                    .withCurrentRevision(currentRev)
                    .withUpdateRevision(updateRev)
                .endStatus()
                .build();
    }

    @Test
    void readsWorkloadBaselineFromLiveStatefulSet() {
        when(statefulSetResource.get()).thenReturn(canaryStatefulSet(4, 0, "shop-v1", "shop-v1"));

        WorkloadBaseline baseline = gateway.getWorkloadBaseline(environment, "team", "shop");

        assertThat(baseline).isEqualTo(new WorkloadBaseline(4, 4, "shop-v1", "shop-v1", "img:v2"));
        assertThat(baseline.isReadyForCanary(4)).isTrue();
    }

    @Test
    void canaryStepConvergesWhenPodsMatchExpectedRevisions() {
        when(statefulSetResource.get()).thenReturn(canaryStatefulSet(4, 3, "shop-v1", "shop-v2"));
        when(labeledPodsOp.list()).thenReturn(new PodListBuilder().withItems(List.of(
                readyPod("shop-0", "shop-v1"),
                readyPod("shop-1", "shop-v1"),
                readyPod("shop-2", "shop-v1"),
                readyPod("shop-3", "shop-v2")
        )).build());

        DeploymentHealth health = gateway.getDeploymentHealth(
                environment, "team", "shop", "p1", new RolloutState(4, 1, "shop-v1", "img:v1"));

        assertThat(health.progress()).isEqualTo(RolloutProgress.STEP_CONVERGED);
        assertThat(health.rolloutComplete()).isFalse();
    }

    @Test
    @SuppressWarnings("unchecked")
    void abortRestoresFullPodTemplateFromControllerRevisionAndStripsPatchDirective() {
        StatefulSet live = canaryStatefulSet(4, 2, "shop-v1", "shop-v2");
        when(statefulSetResource.get()).thenReturn(live);
        when(statefulSetResource.edit(any(UnaryOperator.class))).thenAnswer(inv -> {
            UnaryOperator<StatefulSet> fn = inv.getArgument(0);
            return fn.apply(live);
        });
        when(labeledPodsOp.list()).thenReturn(new PodListBuilder().build());

        Map<String, Object> templateMap = new LinkedHashMap<>();
        templateMap.put("$patch", "replace");
        templateMap.put("spec", Map.of(
                "serviceAccountName", "old-sa",
                "containers", List.of(Map.of("name", "shop", "image", "img:v1"))
        ));
        GenericKubernetesResource data = new GenericKubernetesResource();
        data.setAdditionalProperty("spec", Map.of("template", templateMap));
        ControllerRevision revision = new ControllerRevisionBuilder()
                .withNewMetadata()
                    .withNamespace("team")
                    .withName("shop-v1")
                    .addNewOwnerReference()
                        .withKind("StatefulSet")
                        .withName("shop")
                        .withUid("sts-uid-1")
                    .endOwnerReference()
                .endMetadata()
                .withData(data)
                .build();
        when(controllerRevisionResource.get()).thenReturn(revision);

        gateway.applyRolloutStep(environment, "team", "shop", "p1", new RolloutState(4, 0, "shop-v1", "img:v1"));

        assertThat(live.getSpec().getUpdateStrategy().getRollingUpdate().getPartition()).isEqualTo(0);
        assertThat(live.getSpec().getTemplate().getSpec().getServiceAccountName()).isEqualTo("old-sa");
        assertThat(live.getSpec().getTemplate().getSpec().getContainers().getFirst().getImage()).isEqualTo("img:v1");
        verify(statefulSetResource).edit(any(UnaryOperator.class));
    }

    @Test
    @SuppressWarnings("unchecked")
    void abortFallsBackToImageRestoreWhenControllerRevisionIsPruned() {
        StatefulSet live = canaryStatefulSet(4, 2, "shop-v1", "shop-v2");
        when(statefulSetResource.get()).thenReturn(live);
        when(statefulSetResource.edit(any(UnaryOperator.class))).thenAnswer(inv -> {
            UnaryOperator<StatefulSet> fn = inv.getArgument(0);
            return fn.apply(live);
        });
        when(controllerRevisionResource.get()).thenReturn(null);
        when(labeledPodsOp.list()).thenReturn(new PodListBuilder().build());

        gateway.applyRolloutStep(environment, "team", "shop", "p1", new RolloutState(4, 0, "shop-v1", "img:v1"));

        assertThat(live.getSpec().getUpdateStrategy().getRollingUpdate().getPartition()).isEqualTo(0);
        assertThat(live.getSpec().getTemplate().getSpec().getContainers().getFirst().getImage()).isEqualTo("img:v1");
    }

    @Test
    @SuppressWarnings("unchecked")
    void applyRuntimeSpecAndRolloutRestartResetLeakedPartitionToZero() {
        StatefulSet live = canaryStatefulSet(4, 3, "shop-v1", "shop-v2");
        when(statefulSetResource.get()).thenReturn(live);
        when(statefulSetResource.edit(any(UnaryOperator.class))).thenAnswer(inv -> {
            UnaryOperator<StatefulSet> fn = inv.getArgument(0);
            return fn.apply(live);
        });
        when(labeledPodsOp.list()).thenReturn(new PodListBuilder().build());

        ApplicationRuntimeSpec.EnvironmentConfig spec = new ApplicationRuntimeSpec.EnvironmentConfig();
        spec.setReplicas(4);
        gateway.applyRuntimeSpec(environment, "team", "shop", spec);
        assertThat(live.getSpec().getUpdateStrategy().getRollingUpdate().getPartition()).isEqualTo(0);

        // Simulate a leaked partition again and verify rolloutRestart resets it too
        KubernetesRollouts.applyPartition(live, 2);
        gateway.rolloutRestart(environment, "team", "shop");
        assertThat(live.getSpec().getUpdateStrategy().getRollingUpdate().getPartition()).isEqualTo(0);
    }
}
