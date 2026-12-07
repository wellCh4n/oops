package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.dto.DeploymentHealth;
import com.github.wellch4n.oops.application.dto.PodMetricSnapshot;
import com.github.wellch4n.oops.application.port.EventStreamSink;
import com.github.wellch4n.oops.application.port.PipelineJobStatus;
import com.github.wellch4n.oops.domain.delivery.Pipeline;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.CacheLookup;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.KubernetesInformerManager;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import com.github.wellch4n.oops.infrastructure.kubernetes.stream.KubernetesPipelineLogStreamGateway;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetBuilder;
import io.fabric8.kubernetes.api.model.apps.StatefulSetList;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobBuilder;
import io.fabric8.kubernetes.api.model.batch.v1.JobList;
import io.fabric8.kubernetes.api.model.batch.v1.JobListBuilder;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.PodMetricsBuilder;
import io.fabric8.kubernetes.api.model.metrics.v1beta1.PodMetricsListBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.dsl.AppsAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.BatchAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.FilterWatchListDeletable;
import io.fabric8.kubernetes.client.dsl.MetricAPIGroupDSL;
import io.fabric8.kubernetes.client.dsl.MixedOperation;
import io.fabric8.kubernetes.client.dsl.NonNamespaceOperation;
import io.fabric8.kubernetes.client.dsl.PodMetricOperation;
import io.fabric8.kubernetes.client.dsl.RollableScalableResource;
import io.fabric8.kubernetes.client.dsl.ScalableResource;
import io.fabric8.kubernetes.client.dsl.V1BatchAPIGroupDSL;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import org.junit.jupiter.api.Test;

class KubernetesInformerGatewaysTests {

    @Test
    void staleStatefulSetInPeerInformerCacheFallsBackToApiServerInsteadOfFalseSuccess() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        // Local informer still has the previous release (p-old) which was converged.
        StatefulSet staleCached = statefulSet(5L, 5L, 1, 1, 1, "p-old");
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.hit(staleCached));

        // API server already has the newly patched StatefulSet (p-new), still rolling out.
        StatefulSet freshFromApi = statefulSet(6L, 6L, 1, 1, 0, "p-new");
        KubernetesClient client = mockStatefulSetGet(clientPool, env, "team", "shop", freshFromApi);
        when(informerManager.listApplicationPods(env, "team", "shop")).thenReturn(Optional.of(List.of()));

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-new");

        assertThat(health.rolloutComplete()).isFalse();
        assertThat(health.workloadMissing()).isFalse();
        verify(client).apps();
    }

    @Test
    void matchingPipelineIdInInformerCacheSkipsApiServerCallsForRolloutHealth() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        StatefulSet freshCached = statefulSet(6L, 6L, 1, 1, 1, "p-new");
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.hit(freshCached));
        when(informerManager.listApplicationPods(env, "team", "shop")).thenReturn(Optional.of(List.of()));

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-new");

        assertThat(health.rolloutComplete()).isTrue();
        verifyNoInteractions(clientPool);
    }

    @Test
    void missingStatefulSetInInformerCacheDoubleChecksApiServerBeforeReportingWorkloadMissing() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.absent());
        // StatefulSet was just created on Machine A and not yet seen by Machine B's informer.
        StatefulSet createdOnPeer = statefulSet(1L, 0L, 1, 0, 0, "p-first");
        mockStatefulSetGet(clientPool, env, "team", "shop", createdOnPeer);
        when(informerManager.listApplicationPods(env, "team", "shop")).thenReturn(Optional.of(List.of()));

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-first");

        assertThat(health.workloadMissing()).isFalse();
        assertThat(health.rolloutComplete()).isFalse();
    }

    @Test
    void findCurrentImageUsesLiveAbsentCacheWithoutCallingApiServer() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.absent());

        assertThat(gateway.findCurrentImage(env, "team", "shop")).isNull();
        verifyNoInteractions(clientPool);
    }

    @Test
    @SuppressWarnings("unchecked")
    void pipelineJobGatewayUsesInformerForHitsAndOnlyQueriesApiServerForMissingIds() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesPipelineJobGateway gateway = new KubernetesPipelineJobGateway(clientPool, informerManager);

        Environment env = environment();
        Job cachedJob = new JobBuilder()
                .withNewMetadata().addToLabels(PipelineBuildPod.PIPELINE_ID_LABEL, "p-cached").endMetadata()
                .withNewStatus().withSucceeded(1).endStatus()
                .build();
        when(informerManager.findPipelineJobByPipelineId(env, "p-cached")).thenReturn(CacheLookup.hit(cachedJob));
        when(informerManager.findPipelineJobByPipelineId(env, "p-fresh-on-peer")).thenReturn(CacheLookup.absent());

        KubernetesClient client = mock(KubernetesClient.class);
        BatchAPIGroupDSL batch = mock(BatchAPIGroupDSL.class);
        V1BatchAPIGroupDSL v1 = mock(V1BatchAPIGroupDSL.class);
        MixedOperation<Job, JobList, ScalableResource<Job>> jobsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Job, JobList, ScalableResource<Job>> nsJobsOp = mock(NonNamespaceOperation.class);
        FilterWatchListDeletable<Job, JobList, ScalableResource<Job>> filtered = mock(FilterWatchListDeletable.class);

        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.batch()).thenReturn(batch);
        when(batch.v1()).thenReturn(v1);
        when(v1.jobs()).thenReturn(jobsOp);
        when(jobsOp.inNamespace("oops-work")).thenReturn(nsJobsOp);
        when(nsJobsOp.withLabelIn(eq(PipelineBuildPod.PIPELINE_ID_LABEL), eq(new String[]{"p-fresh-on-peer"})))
                .thenReturn(filtered);

        Job peerJob = new JobBuilder()
                .withNewMetadata().addToLabels(PipelineBuildPod.PIPELINE_ID_LABEL, "p-fresh-on-peer").endMetadata()
                .withNewStatus().withActive(1).endStatus()
                .build();
        when(filtered.list()).thenReturn(new JobListBuilder().withItems(peerJob).build());

        Map<String, PipelineJobStatus> statuses = gateway.getStatuses(env, List.of("p-cached", "p-fresh-on-peer"));

        assertThat(statuses).containsEntry("p-cached", PipelineJobStatus.SUCCEEDED);
        assertThat(statuses).containsEntry("p-fresh-on-peer", PipelineJobStatus.RUNNING);
    }

    @Test
    void metricsGatewayReadsApplicationPodNamesFromInformerWithoutListingPods() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationMetricsGateway gateway = new KubernetesApplicationMetricsGateway(clientPool, informerManager);

        Environment env = environment();
        Pod cachedPod = new PodBuilder().withNewMetadata().withName("shop-0").endMetadata().build();
        when(informerManager.listApplicationPods(env, "team", "shop")).thenReturn(Optional.of(List.of(cachedPod)));

        KubernetesClient client = mock(KubernetesClient.class);
        MetricAPIGroupDSL top = mock(MetricAPIGroupDSL.class);
        PodMetricOperation podMetricsOp = mock(PodMetricOperation.class);
        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.top()).thenReturn(top);
        when(top.pods()).thenReturn(podMetricsOp);
        when(podMetricsOp.metrics("team")).thenReturn(new PodMetricsListBuilder()
                .withItems(new PodMetricsBuilder()
                        .withNewMetadata().withName("shop-0").endMetadata()
                        .addNewContainer()
                            .withName("shop")
                            .addToUsage("cpu", new Quantity("250m"))
                            .addToUsage("memory", new Quantity("128Mi"))
                        .endContainer()
                        .build())
                .build());

        List<PodMetricSnapshot> metrics = gateway.getCurrentMetrics(env, "team", "shop");

        assertThat(metrics).hasSize(1);
        assertThat(metrics.getFirst().podName()).isEqualTo("shop-0");
        assertThat(metrics.getFirst().cpuMillis()).isEqualTo(250L);
        verify(client, never()).pods();
    }

    @Test
    @SuppressWarnings("unchecked")
    void pipelineWatchStepsUsesSharedInformerAndCompletesWithoutDirectClient() throws Exception {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesPipelineLogStreamGateway gateway = new KubernetesPipelineLogStreamGateway(clientPool, informerManager);

        Environment env = environment();
        Pipeline pipeline = new Pipeline();
        pipeline.setId("p1");
        pipeline.setNamespace("team");
        pipeline.setApplicationName("shop");
        String jobName = pipeline.getName();

        Job cachedJob = new JobBuilder()
                .withNewMetadata().withNamespace("oops-work").withName(jobName).endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewInitContainer().withName("fetch").endInitContainer()
                            .addNewContainer().withName("done").endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();
        when(informerManager.findPipelineJobByName(env, jobName)).thenReturn(CacheLookup.hit(cachedJob));

        Pod finishedPod = new PodBuilder()
                .withNewMetadata().withName(jobName + "-abc").endMetadata()
                .withNewStatus()
                    .withPhase("Succeeded")
                    .addNewInitContainerStatus()
                        .withName("fetch")
                        .withNewState().withNewTerminated().withExitCode(0).endTerminated().endState()
                    .endInitContainerStatus()
                    .addNewContainerStatus()
                        .withName("done")
                        .withNewState().withNewTerminated().withExitCode(0).endTerminated().endState()
                    .endContainerStatus()
                .endStatus()
                .build();

        AutoCloseable subscription = mock(AutoCloseable.class);
        when(informerManager.subscribePipelinePods(eq(env), eq(jobName), any(), any(), any()))
                .thenAnswer(invocation -> {
                    Consumer<Pod> onUpdated = invocation.getArgument(2);
                    onUpdated.accept(finishedPod);
                    return Optional.of(subscription);
                });

        List<String> eventNames = new ArrayList<>();
        CountDownLatch closed = new CountDownLatch(1);
        AtomicBoolean isOpen = new AtomicBoolean(true);
        EventStreamSink sink = new EventStreamSink() {
            @Override
            public boolean isOpen() {
                return isOpen.get();
            }

            @Override
            public void send(String event, String id, String data) {
                eventNames.add(event);
            }

            @Override
            public void close() {
                isOpen.set(false);
                closed.countDown();
            }
        };

        gateway.watchSteps(pipeline, env, sink);

        assertThat(closed.await(5, TimeUnit.SECONDS)).isTrue();
        assertThat(eventNames).containsExactly("steps", "status", "end");
        verify(subscription).close();
        verifyNoInteractions(clientPool);
    }

    private static Environment environment() {
        Environment env = new Environment();
        env.setName("prod");
        env.setWorkNamespace("oops-work");
        env.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s-prod", "tok"));
        return env;
    }

    private static StatefulSet statefulSet(long gen, long obsGen, int desired, int updated, int ready, String pipelineId) {
        return new StatefulSetBuilder()
                .withNewMetadata()
                    .withNamespace("team")
                    .withName("shop")
                    .withGeneration(gen)
                    .addToAnnotations(StatefulSetProcessor.PIPELINE_ID_ANNOTATION, pipelineId)
                .endMetadata()
                .withNewSpec().withReplicas(desired).endSpec()
                .withNewStatus()
                    .withObservedGeneration(obsGen)
                    .withUpdatedReplicas(updated)
                    .withReadyReplicas(ready)
                .endStatus()
                .build();
    }

    @SuppressWarnings("unchecked")
    private static KubernetesClient mockStatefulSetGet(KubernetesClientPool clientPool,
                                                       Environment env,
                                                       String namespace,
                                                       String name,
                                                       StatefulSet result) {
        KubernetesClient client = mock(KubernetesClient.class);
        AppsAPIGroupDSL apps = mock(AppsAPIGroupDSL.class);
        MixedOperation<StatefulSet, StatefulSetList, RollableScalableResource<StatefulSet>> stsOp = mock(MixedOperation.class);
        NonNamespaceOperation<StatefulSet, StatefulSetList, RollableScalableResource<StatefulSet>> nsOp = mock(NonNamespaceOperation.class);
        RollableScalableResource<StatefulSet> namedOp = mock(RollableScalableResource.class);

        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.apps()).thenReturn(apps);
        when(apps.statefulSets()).thenReturn(stsOp);
        when(stsOp.inNamespace(namespace)).thenReturn(nsOp);
        when(nsOp.withName(name)).thenReturn(namedOp);
        when(namedOp.get()).thenReturn(result);
        return client;
    }
}
