package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationWorkloadEvent;
import com.github.wellch4n.oops.application.event.PipelineBuildJobEvent;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesNodeAffinities;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.api.model.ManagedFieldsEntryBuilder;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodBuilder;
import io.fabric8.kubernetes.api.model.Quantity;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetBuilder;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.informers.ResourceEventHandler;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import io.fabric8.kubernetes.client.informers.cache.Cache;
import io.fabric8.kubernetes.client.informers.cache.Indexer;
import io.fabric8.kubernetes.client.informers.cache.Store;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executor;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.context.ApplicationEventPublisher;

class KubernetesInformerManagerTests {

    private EnvironmentRepository environmentRepository;
    private List<Object> publishedEvents;
    private Map<String, FakeBundle> createdBundles;
    private AtomicInteger creationCount;
    private AtomicReference<Instant> now;
    private KubernetesInformerManager manager;

    @BeforeEach
    void setUp() {
        environmentRepository = mock(EnvironmentRepository.class);
        publishedEvents = new ArrayList<>();
        createdBundles = new ConcurrentHashMap<>();
        creationCount = new AtomicInteger();
        now = new AtomicReference<>(Instant.parse("2026-12-08T00:00:00Z"));
        Clock testClock = new Clock() {
            @Override
            public ZoneOffset getZone() {
                return ZoneOffset.UTC;
            }

            @Override
            public Clock withZone(ZoneId zone) {
                return this;
            }

            @Override
            public Instant instant() {
                return now.get();
            }
        };

        ApplicationEventPublisher publisher = publishedEvents::add;
        manager = new KubernetesInformerManager(
                environmentRepository,
                publisher,
                (name, fingerprint, executor, hooks) -> {
                    creationCount.incrementAndGet();
                    FakeBundle fake = new FakeBundle(name, fingerprint, executor, hooks);
                    createdBundles.put(name, fake);
                    return fake.bundle;
                },
                Runnable::run,
                testClock
        );
    }

    @Test
    void multipleSubscribersShareOneInformerAndReceiveUpdatesAndStopNotification() throws Exception {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle fake = createdBundles.get("prod");

        Pod initialPod = appPod("team", "shop", "shop-0", "Pending", null);
        fake.appPodList.add(initialPod);

        List<List<Pod>> sub1Snapshots = new ArrayList<>();
        List<List<Pod>> sub2Snapshots = new ArrayList<>();
        AtomicInteger sub1Unavailable = new AtomicInteger();
        AtomicInteger sub2Unavailable = new AtomicInteger();

        AutoCloseable sub1 = manager.subscribeApplicationPods(env, "team", "shop", sub1Snapshots::add, sub1Unavailable::incrementAndGet).orElseThrow();
        AutoCloseable sub2 = manager.subscribeApplicationPods(env, "team", "shop", sub2Snapshots::add, sub2Unavailable::incrementAndGet).orElseThrow();

        assertThat(sub1Snapshots).hasSize(1);
        assertThat(sub2Snapshots).hasSize(1);

        // Live update fans out to both subscribers from the single informer.
        Pod runningPod = appPod("team", "shop", "shop-0", "Running", null);
        fake.appPodList.clear();
        fake.appPodList.add(runningPod);
        fake.appPodHandler.get().onUpdate(initialPod, runningPod);

        assertThat(sub1Snapshots).hasSize(2);
        assertThat(sub2Snapshots).hasSize(2);
        assertThat(sub2Snapshots.get(1).getFirst().getStatus().getPhase()).isEqualTo("Running");

        // Closing one subscriber leaves the other receiving updates.
        sub1.close();
        fake.appPodHandler.get().onUpdate(runningPod, runningPod);
        assertThat(sub1Snapshots).hasSize(2);
        assertThat(sub2Snapshots).hasSize(3);

        // Informer permanent stop notifies remaining active subscribers so browsers reconnect.
        fake.appPodsStopped.complete(null);
        assertThat(sub1Unavailable.get()).isZero();
        assertThat(sub2Unavailable.get()).isEqualTo(1);
        sub2.close();
    }

    @Test
    void fingerprintDriftSwapsBundleClosesOldOneAndNotifiesSubscribers() {
        Environment v1 = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(v1);
        FakeBundle first = createdBundles.get("prod");

        AtomicInteger unavailable = new AtomicInteger();
        manager.subscribeApplicationPods(v1, "team", "shop", _ -> {}, unavailable::incrementAndGet).orElseThrow();

        // Simulate cluster token rotated on another OOPS server and read from DB on this server.
        Environment v2 = environment("prod", "https://k8s-a", "tok-2", "oops-work");
        manager.listApplicationPods(v2, "team", "shop");

        assertThat(creationCount.get()).isEqualTo(2);
        assertThat(first.bundle.isClosed()).isTrue();
        assertThat(unavailable.get()).isEqualTo(1);
        verify(first.client).close();
    }

    @Test
    void reconcileRemovesDeletedEnvironmentsFromPeerNodes() {
        Environment prod = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        Environment staging = environment("staging", "https://k8s-b", "tok-2", "oops-work");
        when(environmentRepository.findAll()).thenReturn(List.of(prod, staging));

        manager.reconcileEnvironments();
        assertThat(manager.activeBundleCount()).isEqualTo(2);
        FakeBundle stagingBundle = createdBundles.get("staging");

        // Another OOPS server deletes staging from MySQL.
        when(environmentRepository.findAll()).thenReturn(List.of(prod));
        manager.reconcileEnvironments();

        assertThat(manager.activeBundleCount()).isEqualTo(1);
        assertThat(stagingBundle.bundle.isClosed()).isTrue();
        verify(stagingBundle.client).close();
    }

    @Test
    void disconnectedInformerReturnsUnavailableSoCallersFallBack() {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle fake = createdBundles.get("prod");

        when(fake.appPods.isWatching()).thenReturn(false);
        when(fake.appStatefulSets.isWatching()).thenReturn(false);
        when(fake.pipelineJobs.isWatching()).thenReturn(false);

        assertThat(manager.listApplicationPods(env, "team", "shop")).isEmpty();
        assertThat(manager.subscribeApplicationPods(env, "team", "shop", _ -> {}, () -> {})).isEmpty();
        assertThat(manager.findApplicationStatefulSet(env, "team", "shop")).isInstanceOf(CacheLookup.Unavailable.class);
        assertThat(manager.findPipelineJobByPipelineId(env, "p1")).isInstanceOf(CacheLookup.Unavailable.class);
    }

    @Test
    void edgeTriggeredPipelineAndWorkloadEventsFireOnlyOnMeaningfulTransitions() {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle fake = createdBundles.get("prod");

        // Non-terminal job update -> no event
        Job runningJob = buildJob("p1", null, null);
        fake.pipelineJobHandler.get().onUpdate(runningJob, runningJob);
        assertThat(publishedEvents).isEmpty();

        // Transition to SUCCEEDED -> emits PipelineBuildJobEvent
        Job succeededJob = buildJob("p1", 1, null);
        fake.pipelineJobHandler.get().onUpdate(runningJob, succeededJob);
        assertThat(publishedEvents).containsExactly(new PipelineBuildJobEvent("prod", "p1"));

        // Repeated update while already SUCCEEDED -> no duplicate event
        fake.pipelineJobHandler.get().onUpdate(succeededJob, succeededJob);
        assertThat(publishedEvents).hasSize(1);

        // Steady-state converged StatefulSet update with same pipeline id -> no event
        StatefulSet convergedP1 = statefulSet("team", "shop", 2L, 2L, 1, 1, 1, "p1");
        fake.appStsHandler.get().onUpdate(convergedP1, convergedP1);
        assertThat(publishedEvents).hasSize(1);

        // Transition from rolling out -> converged emits ApplicationWorkloadEvent
        StatefulSet rollingP2 = statefulSet("team", "shop", 3L, 3L, 1, 1, 0, "p2");
        StatefulSet convergedP2 = statefulSet("team", "shop", 3L, 3L, 1, 1, 1, "p2");
        fake.appStsHandler.get().onUpdate(rollingP2, convergedP2);
        assertThat(publishedEvents).hasSize(2);
        assertThat(publishedEvents.get(1)).isEqualTo(new ApplicationWorkloadEvent("prod", "team", "shop"));

        // Same-tag redeploy: already converged, but oops.pipeline.id changed -> emits event
        StatefulSet convergedP3 = statefulSet("team", "shop", 3L, 3L, 1, 1, 1, "p3");
        fake.appStsHandler.get().onUpdate(convergedP2, convergedP3);
        assertThat(publishedEvents).hasSize(3);

        // Pod entering CrashLoopBackOff emits ApplicationWorkloadEvent once, not on repeat updates
        Pod pendingPod = appPod("team", "shop", "shop-0", "Pending", "ContainerCreating");
        Pod crashingPod = appPod("team", "shop", "shop-0", "Running", "CrashLoopBackOff");
        fake.appPodHandler.get().onUpdate(pendingPod, crashingPod);
        fake.appPodHandler.get().onUpdate(crashingPod, crashingPod);
        assertThat(publishedEvents).hasSize(4);
        assertThat(publishedEvents.get(3)).isEqualTo(new ApplicationWorkloadEvent("prod", "team", "shop"));
    }

    @Test
    void stoppedInformerBundleSelfHealsAfterCooldownWithoutDisruptingActiveSubscribers() throws Exception {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle first = createdBundles.get("prod");
        assertThat(creationCount.get()).isEqualTo(1);

        // Simulate cluster-wide appPods informer permanently stopping on initial 403 while pipelinePods stays live.
        when(first.appPods.isRunning()).thenReturn(false);
        when(first.appPods.isWatching()).thenReturn(false);

        // Within cooldown: does not thrash bundle creation on repeated lookups.
        manager.listApplicationPods(env, "team", "shop");
        assertThat(creationCount.get()).isEqualTo(1);
        assertThat(first.bundle.isClosed()).isFalse();

        // Advance past cooldown while a pipeline log viewer is still subscribed to pipelinePods -> defer recycle.
        AutoCloseable activePipelineSub = manager.subscribePipelinePods(env, "shop-pipeline-1", _ -> {}, () -> {}, () -> {})
                .orElseThrow();
        now.set(now.get().plus(Duration.ofMinutes(2)));
        manager.listApplicationPods(env, "team", "shop");
        assertThat(creationCount.get()).isEqualTo(1);
        assertThat(first.bundle.isClosed()).isFalse();

        // Once the active stream closes, the next reconcile/lookup recycles the degraded bundle so newly granted RBAC takes effect.
        activePipelineSub.close();
        manager.listApplicationPods(env, "team", "shop");
        assertThat(creationCount.get()).isEqualTo(2);
        assertThat(first.bundle.isClosed()).isTrue();
        verify(first.client).close();
    }

    @Test
    void initialListOnAddBeforeSyncDoesNotFloodEventsWhileLiveWatchOnAddEmits() {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle fake = createdBundles.get("prod");

        when(fake.appStatefulSets.hasSynced()).thenReturn(false);
        when(fake.pipelineJobs.hasSynced()).thenReturn(false);
        when(fake.appPods.hasSynced()).thenReturn(false);

        fake.appStsHandler.get().onAdd(statefulSet("team", "shop", 1L, 1L, 1, 1, 1, "p1"));
        fake.pipelineJobHandler.get().onAdd(buildJob("p1", 1, null));
        fake.appPodHandler.get().onAdd(appPod("team", "shop", "shop-0", "Running", "CrashLoopBackOff"));
        assertThat(publishedEvents).isEmpty();

        // After initial sync completes, live watch ADDED events do emit notifications.
        when(fake.pipelineJobs.hasSynced()).thenReturn(true);
        fake.pipelineJobHandler.get().onAdd(buildJob("p2", 1, null));
        assertThat(publishedEvents).containsExactly(new PipelineBuildJobEvent("prod", "p2"));
    }

    @Test
    void cacheTrimmersStripHeavySpecAndManagedFieldsWhilePreservingRuntimeFields() {
        Pod heavyPod = new PodBuilder()
                .withNewMetadata()
                    .withNamespace("team")
                    .withName("shop-0")
                    .addToLabels("oops.app.name", "shop")
                    .addToAnnotations("kubectl.kubernetes.io/last-applied-configuration", "{\"huge\":true}")
                    .addToAnnotations("custom", "keep")
                    .withManagedFields(new ManagedFieldsEntryBuilder().withManager("kubelet").build())
                .endMetadata()
                .withNewSpec()
                    .withNodeName("node-1")
                    .addNewContainer().withName("shop").withCommand("sh", "-c", "long-script").endContainer()
                    .addNewVolume().withName("vol").endVolume()
                .endSpec()
                .withNewStatus().withPhase("Running").withPodIP("10.0.0.5").endStatus()
                .build();

        Pod trimmedPod = InformerSupport.trimPodForCache(heavyPod);
        assertThat(trimmedPod.getMetadata().getManagedFields()).isNull();
        assertThat(trimmedPod.getMetadata().getAnnotations()).containsOnlyKeys("custom");
        assertThat(trimmedPod.getSpec().getNodeName()).isEqualTo("node-1");
        assertThat(trimmedPod.getSpec().getContainers()).isEmpty();
        assertThat(trimmedPod.getSpec().getVolumes()).isEmpty();
        assertThat(trimmedPod.getStatus().getPodIP()).isEqualTo("10.0.0.5");

        Job heavyJob = new JobBuilder()
                .withNewMetadata()
                    .withNamespace("oops-work")
                    .withName("shop-pipeline-p1")
                    .addToLabels(PipelineBuildPod.PIPELINE_ID_LABEL, "p1")
                    .withManagedFields(new ManagedFieldsEntryBuilder().withManager("controller").build())
                .endMetadata()
                .withNewSpec()
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewInitContainer().withName("clone").withArgs("git clone ...").endInitContainer()
                            .addNewContainer().withName("done").withArgs("echo done").endContainer()
                            .addNewVolume().withName("workspace").endVolume()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .withNewStatus().withSucceeded(1).endStatus()
                .build();

        Job trimmedJob = InformerSupport.trimJobForCache(heavyJob);
        assertThat(trimmedJob.getMetadata().getManagedFields()).isNull();
        var jobPodSpec = trimmedJob.getSpec().getTemplate().getSpec();
        assertThat(jobPodSpec.getInitContainers()).extracting("name").containsExactly("clone");
        assertThat(jobPodSpec.getInitContainers().getFirst().getArgs()).isEmpty();
        assertThat(jobPodSpec.getContainers()).extracting("name").containsExactly("done");
        assertThat(jobPodSpec.getVolumes()).isEmpty();

        StatefulSet heavySts = new StatefulSetBuilder()
                .withNewMetadata()
                    .withNamespace("team")
                    .withName("shop")
                    .withUid("uid-1")
                    .withGeneration(2L)
                    .withManagedFields(new ManagedFieldsEntryBuilder().withManager("kubectl").build())
                .endMetadata()
                .withNewSpec()
                    .withReplicas(3)
                    .withNewTemplate()
                        .withNewSpec()
                            .withServiceAccountName("app-sa")
                            .withPriorityClassName("oops-high-priority")
                            .withAffinity(KubernetesNodeAffinities.requireNodes(List.of("node-1")))
                            .addNewContainer()
                                .withName("shop")
                                .withImage("registry/shop:v1")
                                .withArgs("--verbose")
                                .withNewResources()
                                    .addToRequests("cpu", new Quantity("500m"))
                                    .addToRequests("nvidia.com/gpu", new Quantity("1"))
                                    .addToLimits("memory", new Quantity("1Gi"))
                                .endResources()
                            .endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .build();

        StatefulSet trimmedSts = InformerSupport.trimStatefulSetForCache(heavySts);
        assertThat(trimmedSts.getMetadata().getManagedFields()).isNull();
        assertThat(trimmedSts.getSpec().getReplicas()).isEqualTo(3);
        var trimmedPodSpec = trimmedSts.getSpec().getTemplate().getSpec();
        assertThat(trimmedPodSpec.getServiceAccountName()).isEqualTo("app-sa");
        assertThat(trimmedPodSpec.getPriorityClassName()).isEqualTo("oops-high-priority");
        assertThat(KubernetesNodeAffinities.extractRequiredNodes(trimmedPodSpec.getAffinity()))
                .contains(List.of("node-1"));
        var stsContainer = trimmedPodSpec.getContainers().getFirst();
        assertThat(stsContainer.getArgs()).isEmpty();
        assertThat(stsContainer.getResources().getRequests()).containsOnlyKeys("cpu");
        assertThat(stsContainer.getResources().getLimits()).containsOnlyKeys("memory");
    }

    @Test
    void statefulSetRuntimeSpecChangeEmitsEventOnlyWhenReplicasOrMainResourcesChange() {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle fake = createdBundles.get("prod");

        StatefulSet initial = statefulSetWithResources("team", "shop", "uid-1", 1L, 1, "500m", "1", "512Mi", "1Gi");
        // onAdd never emits runtime spec sync event
        fake.appStsHandler.get().onAdd(initial);
        assertThat(publishedEvents.stream().filter(ApplicationRuntimeSpecChangedEvent.class::isInstance)).isEmpty();

        // Status / annotation-only update -> no runtime spec event
        StatefulSet statusOnly = statefulSetWithResources("team", "shop", "uid-1", 1L, 1, "500m", "1", "512Mi", "1Gi");
        statusOnly.getStatus().setReadyReplicas(0);
        fake.appStsHandler.get().onUpdate(initial, statusOnly);
        assertThat(publishedEvents.stream().filter(ApplicationRuntimeSpecChangedEvent.class::isInstance)).isEmpty();

        // Replicas & memory limit changed -> emits normalized event
        StatefulSet scaled = statefulSetWithResources("team", "shop", "uid-1", 2L, 3, "500m", "1", "512Mi", "2Gi");
        fake.appStsHandler.get().onUpdate(initial, scaled);
        assertThat(publishedEvents.stream().filter(ApplicationRuntimeSpecChangedEvent.class::isInstance).toList())
                .containsExactly(new ApplicationRuntimeSpecChangedEvent(
                        "prod", "team", "shop", "uid-1", 2L, 3, "0.5", "1", "512", "2048"));
        assertThat(publishedEvents.stream().filter(ApplicationExpertConfigChangedEvent.class::isInstance)).isEmpty();
    }

    @Test
    void statefulSetExpertConfigChangeEmitsEventOnlyWhenExpertFieldsChange() {
        Environment env = environment("prod", "https://k8s-a", "tok-1", "oops-work");
        manager.ensureBundle(env);
        FakeBundle fake = createdBundles.get("prod");

        StatefulSet initial = statefulSetWithResources("team", "shop", "uid-1", 1L, 1, "500m", "1", "512Mi", "1Gi");
        fake.appStsHandler.get().onAdd(initial);
        assertThat(publishedEvents.stream().filter(ApplicationExpertConfigChangedEvent.class::isInstance)).isEmpty();

        // Changing serviceAccountName from null to "default" is a semantic no-op -> no event
        StatefulSet defaultSa = statefulSetWithResources("team", "shop", "uid-1", 2L, 1, "500m", "1", "512Mi", "1Gi");
        defaultSa.getSpec().getTemplate().getSpec().setServiceAccountName("default");
        fake.appStsHandler.get().onUpdate(initial, defaultSa);
        assertThat(publishedEvents.stream().filter(ApplicationExpertConfigChangedEvent.class::isInstance)).isEmpty();

        // Changing SA, priorityClassName and node affinity -> emits normalized event
        StatefulSet updated = statefulSetWithResources("team", "shop", "uid-1", 3L, 1, "500m", "1", "512Mi", "1Gi");
        updated.getSpec().getTemplate().getSpec().setServiceAccountName("custom-sa");
        updated.getSpec().getTemplate().getSpec().setPriorityClassName("oops-high-priority");
        updated.getSpec().getTemplate().getSpec().setAffinity(
                KubernetesNodeAffinities.requireNodes(List.of("node-b", "node-a")));
        fake.appStsHandler.get().onUpdate(defaultSa, updated);
        assertThat(publishedEvents.stream().filter(ApplicationExpertConfigChangedEvent.class::isInstance).toList())
                .containsExactly(new ApplicationExpertConfigChangedEvent(
                        "prod", "team", "shop", "uid-1", 3L,
                        "custom-sa", true, "HIGH", true, List.of("node-a", "node-b")));
    }

    private static StatefulSet statefulSetWithResources(
            String ns, String name, String uid, long gen, int replicas,
            String cpuReq, String cpuLim, String memReq, String memLim) {
        return new StatefulSetBuilder()
                .withNewMetadata()
                    .withNamespace(ns)
                    .withName(name)
                    .withUid(uid)
                    .withGeneration(gen)
                .endMetadata()
                .withNewSpec()
                    .withReplicas(replicas)
                    .withNewTemplate()
                        .withNewSpec()
                            .addNewContainer()
                                .withName(name)
                                .withImage("registry/" + name + ":v1")
                                .withNewResources()
                                    .addToRequests("cpu", new Quantity(cpuReq))
                                    .addToRequests("memory", new Quantity(memReq))
                                    .addToLimits("cpu", new Quantity(cpuLim))
                                    .addToLimits("memory", new Quantity(memLim))
                                .endResources()
                            .endContainer()
                        .endSpec()
                    .endTemplate()
                .endSpec()
                .withNewStatus()
                    .withObservedGeneration(gen)
                    .withUpdatedReplicas(replicas)
                    .withReadyReplicas(replicas)
                .endStatus()
                .build();
    }

    private static Environment environment(String name, String url, String token, String workNamespace) {
        Environment env = new Environment();
        env.setName(name);
        env.setKubernetesApiServer(Environment.KubernetesApiServer.of(url, token));
        env.setWorkNamespace(workNamespace);
        return env;
    }

    private static Pod appPod(String ns, String app, String name, String phase, String waitingReason) {
        PodBuilder builder = new PodBuilder()
                .withNewMetadata()
                    .withNamespace(ns)
                    .withName(name)
                    .addToLabels("oops.app.name", app)
                .endMetadata()
                .withNewStatus()
                    .withPhase(phase)
                .endStatus();
        if (waitingReason != null) {
            builder.editStatus()
                    .addNewContainerStatus()
                        .withName(app)
                        .withNewState()
                            .withNewWaiting().withReason(waitingReason).endWaiting()
                        .endState()
                    .endContainerStatus()
                    .endStatus();
        }
        return builder.build();
    }

    private static StatefulSet statefulSet(String ns, String name, long gen, long obsGen,
                                           int desired, int updated, int ready, String pipelineId) {
        return new StatefulSetBuilder()
                .withNewMetadata()
                    .withNamespace(ns)
                    .withName(name)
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

    private static Job buildJob(String pipelineId, Integer succeeded, Integer failed) {
        return new JobBuilder()
                .withNewMetadata()
                    .withNamespace("oops-work")
                    .withName("oops-build-" + pipelineId)
                    .addToLabels(PipelineBuildPod.PIPELINE_ID_LABEL, pipelineId)
                .endMetadata()
                .withNewStatus()
                    .withSucceeded(succeeded)
                    .withFailed(failed)
                .endStatus()
                .build();
    }

    @SuppressWarnings("unchecked")
    private static final class FakeBundle {
        final KubernetesClient client = mock(KubernetesClient.class);
        final SharedIndexInformer<Pod> appPods = mock(SharedIndexInformer.class);
        final SharedIndexInformer<StatefulSet> appStatefulSets = mock(SharedIndexInformer.class);
        final SharedIndexInformer<Job> pipelineJobs = mock(SharedIndexInformer.class);
        final SharedIndexInformer<Pod> pipelinePods = mock(SharedIndexInformer.class);

        final Indexer<Pod> appPodIndexer = mock(Indexer.class);
        final Store<StatefulSet> appStsStore = mock(Store.class);
        final Indexer<Job> jobIndexer = mock(Indexer.class);
        final Indexer<Pod> pipelinePodIndexer = mock(Indexer.class);

        final List<Pod> appPodList = new ArrayList<>();
        final CompletableFuture<Void> appPodsStopped = new CompletableFuture<>();
        final CompletableFuture<Void> pipelinePodsStopped = new CompletableFuture<>();

        final AtomicReference<ResourceEventHandler<Pod>> appPodHandler = new AtomicReference<>();
        final AtomicReference<ResourceEventHandler<StatefulSet>> appStsHandler = new AtomicReference<>();
        final AtomicReference<ResourceEventHandler<Job>> pipelineJobHandler = new AtomicReference<>();
        final AtomicReference<ResourceEventHandler<Pod>> pipelinePodHandler = new AtomicReference<>();

        final EnvironmentInformerBundle bundle;

        FakeBundle(String name,
                   EnvironmentInformerBundle.Fingerprint fingerprint,
                   Executor executor,
                   EnvironmentInformerBundle.LifecycleHooks hooks) {
            configureLive(appPods, appPodsStopped, appPodHandler);
            configureLive(appStatefulSets, new CompletableFuture<>(), appStsHandler);
            configureLive(pipelineJobs, new CompletableFuture<>(), pipelineJobHandler);
            configureLive(pipelinePods, pipelinePodsStopped, pipelinePodHandler);

            when(appPods.getIndexer()).thenReturn(appPodIndexer);
            when(appPodIndexer.byIndex(InformerSupport.APP_KEY_INDEX, "team/shop"))
                    .thenAnswer(_ -> List.copyOf(appPodList));

            when(appStatefulSets.getStore()).thenReturn(appStsStore);
            when(pipelineJobs.getIndexer()).thenReturn(jobIndexer);
            when(pipelinePods.getIndexer()).thenReturn(pipelinePodIndexer);

            this.bundle = new EnvironmentInformerBundle(
                    name, fingerprint, client, appPods, appStatefulSets, pipelineJobs, pipelinePods, executor, hooks);
            this.bundle.wireAndStart();
        }

        private static <T> void configureLive(SharedIndexInformer<T> informer,
                                              CompletableFuture<Void> stopped,
                                              AtomicReference<ResourceEventHandler<T>> handlerRef) {
            when(informer.isRunning()).thenReturn(true);
            when(informer.hasSynced()).thenReturn(true);
            when(informer.isWatching()).thenReturn(true);
            when(informer.stopped()).thenReturn(stopped);
            when(informer.addEventHandler(any())).thenAnswer(invocation -> {
                handlerRef.set(invocation.getArgument(0));
                return informer;
            });
        }
    }
}
