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
import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.CacheLookup;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.KubernetesInformerManager;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import com.github.wellch4n.oops.infrastructure.kubernetes.stream.KubernetesPipelineLogStreamGateway;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodListBuilder;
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
import io.fabric8.kubernetes.client.dsl.PodResource;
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
import java.util.concurrent.atomic.AtomicInteger;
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
        StatefulSet freshFromApi = statefulSet(6L, 6L, 1, 1, 0, "p-new", "shop-rev-6");
        KubernetesClient client = mockStatefulSetAndPodsGet(clientPool, env, "team", "shop", freshFromApi, List.of());
        // Even if the peer's local Pod informer still holds an old crashing pod, it must not be consulted when
        // StatefulSet had to fall back to the API server.
        when(informerManager.listApplicationPods(env, "team", "shop"))
                .thenReturn(Optional.of(List.of(crashingPod("shop-0", "shop-rev-6", "CrashLoopBackOff"))));

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-new", null);

        assertThat(health.rolloutComplete()).isFalse();
        assertThat(health.workloadMissing()).isFalse();
        assertThat(health.hasFailure()).isFalse();
        verify(client).apps();
        verify(client).pods();
        verify(informerManager, never()).listApplicationPods(any(), any(), any());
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

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-new", null);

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
        mockStatefulSetAndPodsGet(clientPool, env, "team", "shop", createdOnPeer, List.of());

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-first", null);

        assertThat(health.workloadMissing()).isFalse();
        assertThat(health.rolloutComplete()).isFalse();
    }

    @Test
    void convergedStatefulSetIgnoresOutOfOrderLaggingPodInformerFailureSnapshot() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        StatefulSet converged = statefulSet(6L, 6L, 1, 1, 1, "p-new", "shop-rev-6");
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.hit(converged));
        // Pod informer watch lags a few milliseconds behind StatefulSet watch and still carries transient ErrImagePull.
        when(informerManager.listApplicationPods(env, "team", "shop"))
                .thenReturn(Optional.of(List.of(crashingPod("shop-0", "shop-rev-6", "ErrImagePull"))));

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-new", null);

        assertThat(health.rolloutComplete()).isTrue();
        assertThat(health.hasFailure()).isFalse();
        verifyNoInteractions(clientPool);
    }

    @Test
    void cachedFatalPodDoubleChecksApiServerBeforeCondemningSameTemplateRedeploy() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        // StatefulSet informer already observed p-redeploy, while Pod informer has not yet processed RolloutUnsticker's delete.
        StatefulSet rollingSameTemplate = statefulSet(5L, 5L, 1, 1, 0, "p-redeploy", "shop-rev-5");
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.hit(rollingSameTemplate));
        when(informerManager.listApplicationPods(env, "team", "shop"))
                .thenReturn(Optional.of(List.of(crashingPod("shop-0", "shop-rev-5", "CrashLoopBackOff"))));

        // Direct API server check confirms RolloutUnsticker already deleted the old pod and the replacement is starting.
        Pod replacementPod = new PodBuilder()
                .withNewMetadata()
                    .withName("shop-0")
                    .addToLabels("controller-revision-hash", "shop-rev-5")
                .endMetadata()
                .withNewStatus().withPhase("Pending").endStatus()
                .build();
        mockStatefulSetAndPodsGet(clientPool, env, "team", "shop", rollingSameTemplate, List.of(replacementPod));

        DeploymentHealth health = gateway.getDeploymentHealth(env, "team", "shop", "p-redeploy", null);

        assertThat(health.hasFailure()).isFalse();
        assertThat(health.rolloutComplete()).isFalse();
    }

    @Test
    void snapshotDeployedImageBypassesStaleInformerCacheForNamespaceMigration() {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesApplicationRuntimeGateway gateway = new KubernetesApplicationRuntimeGateway(clientPool, informerManager);

        Environment env = environment();
        when(informerManager.findApplicationStatefulSet(env, "team", "shop"))
                .thenReturn(CacheLookup.absent());
        StatefulSet liveOnApi = new StatefulSetBuilder()
                .withNewMetadata().withNamespace("team").withName("shop").endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewContainer().withName("shop").withImage("registry.local/shop:v2").endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();
        mockStatefulSetAndPodsGet(clientPool, env, "team", "shop", liveOnApi, List.of());

        assertThat(gateway.snapshotDeployedImage(env, "team", "shop")).isEqualTo("registry.local/shop:v2");
        verify(informerManager, never()).findApplicationStatefulSet(any(), any(), any());
    }

    @Test
    void deadlineExceededJobConditionReportsFailedEvenWhenFailedCountIsNull() {
        Job timedOutJob = new JobBuilder()
                .withNewMetadata().addToLabels(PipelineBuildPod.PIPELINE_ID_LABEL, "p-timeout").endMetadata()
                .withNewStatus()
                    .addNewCondition()
                        .withType("Failed")
                        .withStatus("True")
                        .withReason("DeadlineExceeded")
                    .endCondition()
                .endStatus()
                .build();

        assertThat(KubernetesPipelineJobGateway.toJobStatus(timedOutJob)).isEqualTo(PipelineJobStatus.FAILED);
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

    @Test
    void streamContainerLogFinishesCleanlyOnPodDeleteWithoutSpawningDirectWatch() throws Exception {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesPipelineLogStreamGateway gateway = new KubernetesPipelineLogStreamGateway(clientPool, informerManager);

        Environment env = environment();
        Pipeline pipeline = new Pipeline();
        pipeline.setId("p-stop");
        pipeline.setNamespace("team");
        pipeline.setApplicationName("shop");
        String jobName = pipeline.getName();

        Job cachedJob = new JobBuilder()
                .withNewMetadata().withNamespace("oops-work").withName(jobName).endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewInitContainer().withName("clone").endInitContainer()
                            .addNewInitContainer().withName("compile").endInitContainer()
                            .addNewContainer().withName("done").endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();
        when(informerManager.findPipelineJobByName(env, jobName)).thenReturn(CacheLookup.hit(cachedJob));

        Pod cloneRunningPod = new PodBuilder()
                .withNewMetadata().withName(jobName + "-pod").endMetadata()
                .withNewStatus()
                    .withPhase("Pending")
                    .addNewInitContainerStatus()
                        .withName("clone")
                        .withNewState().withNewRunning().endRunning().endState()
                    .endInitContainerStatus()
                .endStatus()
                .build();

        AutoCloseable subscription = mock(AutoCloseable.class);
        AtomicInteger subscribeCalls = new AtomicInteger();
        when(informerManager.subscribePipelinePods(eq(env), eq(jobName), any(), any(), any()))
                .thenAnswer(invocation -> {
                    int call = subscribeCalls.incrementAndGet();
                    Consumer<Pod> onUpdated = invocation.getArgument(2);
                    Runnable onDeleted = invocation.getArgument(3);
                    if (call == 1) {
                        // awaitPod sees the build pod immediately.
                        onUpdated.accept(cloneRunningPod);
                    } else {
                        // awaitContainerStarted("compile"): user stops pipeline, deleting the pod before compile starts.
                        onUpdated.accept(cloneRunningPod);
                        onDeleted.run();
                    }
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

        gateway.streamContainerLog(pipeline, env, "compile", null, sink);

        assertThat(closed.await(3, TimeUnit.SECONDS)).isTrue();
        assertThat(eventNames).containsExactly("end");
        verifyNoInteractions(clientPool);
    }

    @Test
    void stoppedPipelineWithPreservedFailedPodEmitsStepStatusesImmediately() throws Exception {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesPipelineLogStreamGateway gateway = new KubernetesPipelineLogStreamGateway(clientPool, informerManager);

        Environment env = environment();
        Pipeline pipeline = new Pipeline();
        pipeline.setId("p-stopped-kept");
        pipeline.setNamespace("team");
        pipeline.setApplicationName("shop");
        pipeline.setStatus(PipelineStatus.STOPPED);
        String jobName = pipeline.getName();

        Job cachedJob = new JobBuilder()
                .withNewMetadata().withNamespace("oops-work").withName(jobName).endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewInitContainer().withName("fetch").endInitContainer()
                            .addNewInitContainer().withName("compile").endInitContainer()
                            .addNewContainer().withName("done").endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();
        when(informerManager.findPipelineJobByName(env, jobName)).thenReturn(CacheLookup.hit(cachedJob));

        Pod stoppedPod = new PodBuilder()
                .withNewMetadata().withName(jobName + "-pod").endMetadata()
                .withNewStatus()
                    .withPhase("Failed")
                    .withReason("DeadlineExceeded")
                    .addNewInitContainerStatus()
                        .withName("fetch")
                        .withNewState().withNewTerminated().withExitCode(0).endTerminated().endState()
                    .endInitContainerStatus()
                    .addNewInitContainerStatus()
                        .withName("compile")
                        .withNewState().withNewTerminated().withExitCode(137).withReason("Error").endTerminated().endState()
                    .endInitContainerStatus()
                .endStatus()
                .build();
        when(informerManager.listPipelinePodsByJobName(env, jobName)).thenReturn(Optional.of(List.of(stoppedPod)));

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
        verifyNoInteractions(clientPool);
    }

    @Test
    @SuppressWarnings("unchecked")
    void stoppedPipelineWithRemovedPodEndsWithErrorInsteadOfHanging() throws Exception {
        KubernetesClientPool clientPool = mock(KubernetesClientPool.class);
        KubernetesInformerManager informerManager = mock(KubernetesInformerManager.class);
        KubernetesPipelineLogStreamGateway gateway = new KubernetesPipelineLogStreamGateway(clientPool, informerManager);

        Environment env = environment();
        Pipeline pipeline = new Pipeline();
        pipeline.setId("p-stopped-gone");
        pipeline.setNamespace("team");
        pipeline.setApplicationName("shop");
        pipeline.setStatus(PipelineStatus.STOPPED);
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
        when(informerManager.listPipelinePodsByJobName(env, jobName)).thenReturn(Optional.of(List.of()));

        KubernetesClient client = mock(KubernetesClient.class);
        MixedOperation<Pod, PodList, PodResource> podsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Pod, PodList, PodResource> nsPodsOp = mock(NonNamespaceOperation.class);
        FilterWatchListDeletable<Pod, PodList, PodResource> labeledPods = mock(FilterWatchListDeletable.class);
        when(clientPool.get(env.getKubernetesApiServer())).thenReturn(client);
        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inNamespace("oops-work")).thenReturn(nsPodsOp);
        when(nsPodsOp.withLabel("job-name", jobName)).thenReturn(labeledPods);
        when(labeledPods.list()).thenReturn(new PodListBuilder().withItems(List.of()).build());

        List<String> stepEvents = new ArrayList<>();
        CountDownLatch stepsClosed = new CountDownLatch(1);
        AtomicBoolean stepsOpen = new AtomicBoolean(true);
        EventStreamSink stepsSink = new EventStreamSink() {
            @Override
            public boolean isOpen() {
                return stepsOpen.get();
            }

            @Override
            public void send(String event, String id, String data) {
                stepEvents.add(event);
            }

            @Override
            public void close() {
                stepsOpen.set(false);
                stepsClosed.countDown();
            }
        };

        gateway.watchSteps(pipeline, env, stepsSink);
        assertThat(stepsClosed.await(5, TimeUnit.SECONDS)).isTrue();
        assertThat(stepEvents).containsExactly("error", "end");

        List<String> logEvents = new ArrayList<>();
        CountDownLatch logClosed = new CountDownLatch(1);
        AtomicBoolean logOpen = new AtomicBoolean(true);
        EventStreamSink logSink = new EventStreamSink() {
            @Override
            public boolean isOpen() {
                return logOpen.get();
            }

            @Override
            public void send(String event, String id, String data) {
                logEvents.add(event);
            }

            @Override
            public void close() {
                logOpen.set(false);
                logClosed.countDown();
            }
        };

        gateway.streamContainerLog(pipeline, env, "fetch", null, logSink);
        assertThat(logClosed.await(5, TimeUnit.SECONDS)).isTrue();
        assertThat(logEvents).containsExactly("error", "end");
    }

    private static Environment environment() {
        Environment env = new Environment();
        env.setName("prod");
        env.setWorkNamespace("oops-work");
        env.setKubernetesApiServer(Environment.KubernetesApiServer.of("https://k8s-prod", "tok"));
        return env;
    }

    private static StatefulSet statefulSet(long gen, long obsGen, int desired, int updated, int ready, String pipelineId) {
        return statefulSet(gen, obsGen, desired, updated, ready, pipelineId, "shop-rev-" + gen);
    }

    private static StatefulSet statefulSet(long gen,
                                           long obsGen,
                                           int desired,
                                           int updated,
                                           int ready,
                                           String pipelineId,
                                           String updateRevision) {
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
                    .withUpdateRevision(updateRevision)
                .endStatus()
                .build();
    }

    private static Pod crashingPod(String name, String revision, String waitingReason) {
        return new PodBuilder()
                .withNewMetadata()
                    .withNamespace("team")
                    .withName(name)
                    .addToLabels("controller-revision-hash", revision)
                .endMetadata()
                .withNewStatus()
                    .withPhase("Running")
                    .addNewContainerStatus()
                        .withName("shop")
                        .withNewState()
                            .withNewWaiting().withReason(waitingReason).endWaiting()
                        .endState()
                    .endContainerStatus()
                .endStatus()
                .build();
    }

    @SuppressWarnings("unchecked")
    private static KubernetesClient mockStatefulSetAndPodsGet(KubernetesClientPool clientPool,
                                                              Environment env,
                                                              String namespace,
                                                              String name,
                                                              StatefulSet result,
                                                              List<Pod> directPods) {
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

        MixedOperation<Pod, PodList, PodResource> podsOp = mock(MixedOperation.class);
        NonNamespaceOperation<Pod, PodList, PodResource> nsPodsOp = mock(NonNamespaceOperation.class);
        FilterWatchListDeletable<Pod, PodList, PodResource> labelFiltered1 = mock(FilterWatchListDeletable.class);
        FilterWatchListDeletable<Pod, PodList, PodResource> labelFiltered2 = mock(FilterWatchListDeletable.class);
        when(client.pods()).thenReturn(podsOp);
        when(podsOp.inNamespace(namespace)).thenReturn(nsPodsOp);
        when(nsPodsOp.withLabel(any(), any())).thenReturn(labelFiltered1);
        when(labelFiltered1.withLabel(any(), any())).thenReturn(labelFiltered2);
        when(labelFiltered2.list()).thenReturn(new PodListBuilder().withItems(directPods).build());
        return client;
    }
}
