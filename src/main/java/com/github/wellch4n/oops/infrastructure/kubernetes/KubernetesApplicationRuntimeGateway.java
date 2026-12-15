package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.wellch4n.oops.application.dto.ApplicationEventView;
import com.github.wellch4n.oops.application.dto.ApplicationPodStatusView;
import com.github.wellch4n.oops.application.dto.DeploymentHealth;
import com.github.wellch4n.oops.application.port.ApplicationRuntimeGateway;
import com.github.wellch4n.oops.application.port.EventStreamSink;
import com.github.wellch4n.oops.domain.application.ApplicationRuntimeSpec;
import com.github.wellch4n.oops.domain.delivery.RolloutProgress;
import com.github.wellch4n.oops.domain.delivery.RolloutState;
import com.github.wellch4n.oops.domain.delivery.WorkloadBaseline;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.shared.OopsTypes;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.CacheLookup;
import com.github.wellch4n.oops.infrastructure.kubernetes.informer.KubernetesInformerManager;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PodStates;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.RolloutUnsticker;
import com.github.wellch4n.oops.infrastructure.kubernetes.stream.KubernetesStreamHandle;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.ContainerStatus;
import io.fabric8.kubernetes.api.model.ListOptionsBuilder;
import io.fabric8.kubernetes.api.model.MicroTime;
import io.fabric8.kubernetes.api.model.ObjectMeta;
import io.fabric8.kubernetes.api.model.ObjectReference;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodCondition;
import io.fabric8.kubernetes.api.model.PodList;
import io.fabric8.kubernetes.api.model.PodTemplateSpec;
import io.fabric8.kubernetes.api.model.ResourceRequirements;
import io.fabric8.kubernetes.api.model.apps.ControllerRevision;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.events.v1.Event;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.KubernetesClientException;
import io.fabric8.kubernetes.client.Watch;
import io.fabric8.kubernetes.client.Watcher;
import io.fabric8.kubernetes.client.WatcherException;
import io.fabric8.kubernetes.client.utils.Serialization;
import java.io.IOException;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.stream.Collectors;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Component;

@Slf4j
@Component
public class KubernetesApplicationRuntimeGateway implements ApplicationRuntimeGateway {

    private static final String CLUSTER_SUFFIX = "cluster.local";
    private static final String CLUSTER_DOMAIN_FORMAT = "%s.%s.svc.%s";
    private static final String APPLICATION_TYPE_LABEL = "oops.type";
    private static final String APPLICATION_NAME_LABEL = "oops.app.name";
    private static final String RESTARTED_AT_ANNOTATION = "kubectl.kubernetes.io/restartedAt";

    private final KubernetesClientPool clientPool;
    private final KubernetesInformerManager informerManager;
    private final ObjectMapper objectMapper = new ObjectMapper();

    @Autowired
    public KubernetesApplicationRuntimeGateway(KubernetesClientPool clientPool,
                                               KubernetesInformerManager informerManager) {
        this.clientPool = clientPool;
        this.informerManager = informerManager;
    }

    KubernetesApplicationRuntimeGateway(KubernetesClientPool clientPool) {
        this(clientPool, null);
    }

    @Override
    public void deleteWorkload(Environment environment, String namespace, String applicationName) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        var statefulSet = client.apps().statefulSets()
                .inNamespace(namespace)
                .withName(applicationName)
                .get();
        if (statefulSet != null) {
            client.apps().statefulSets()
                    .inNamespace(namespace)
                    .withName(applicationName)
                    .delete();
        }
    }

    @Override
    public void applyRuntimeSpec(Environment environment,
                                 String namespace,
                                 String applicationName,
                                 ApplicationRuntimeSpec.EnvironmentConfig runtimeSpec) {
        var client = clientPool.get(environment.getKubernetesApiServer());

        // Nothing to apply live until the application has been deployed once, and
        // the spec is stored either way — the deploy reads it when it builds the
        // StatefulSet. Without this guard the ordinary first-time flow, where a
        // user sets resources before the first deploy, scales an object that does
        // not exist and logs a Kubernetes 404 that looks like a real failure.
        var statefulSet = client.apps().statefulSets()
                .inNamespace(namespace)
                .withName(applicationName)
                .get();
        if (statefulSet == null) {
            return;
        }

        // Apply replicas and main-container CPU/memory together in a single atomic StatefulSet edit so
        // Kubernetes emits one coherent update event (never an intermediate half-applied state where
        // replicas changed while resources still hold old values) and clearing all resource fields also
        // removes them live on the cluster.
        AtomicBoolean resourcesChanged = new AtomicBoolean(false);
        client.apps().statefulSets().inNamespace(namespace).withName(applicationName)
                .edit(existing -> {
                    if (existing.getSpec() == null) {
                        return existing;
                    }
                    KubernetesRollouts.resetPartition(existing);
                    if (runtimeSpec.getReplicas() != null) {
                        existing.getSpec().setReplicas(runtimeSpec.getReplicas());
                    }
                    Container container = KubernetesRuntimeSpecs.findApplicationContainer(existing, applicationName);
                    if (container != null) {
                        ResourceRequirements previous = container.getResources();
                        ResourceRequirements merged = KubernetesRuntimeSpecs.mergeCpuAndMemory(previous, runtimeSpec);
                        if (!KubernetesRuntimeSpecs.sameCpuAndMemory(previous, merged)) {
                            container.setResources(merged);
                            resourcesChanged.set(true);
                        }
                    }
                    return existing;
                });

        // Only a container-resource edit writes a new pod-template revision (plain replica scaling does
        // not). Under OrderedReady the controller never replaces a pod that is not running and ready —
        // so the crash-looping pod this change is often meant to repair (e.g. raising the memory limit
        // of an OOMKilled app) would block its own fix forever.
        if (resourcesChanged.get()) {
            RolloutUnsticker.deleteRolloutBlockingPods(client, namespace, applicationPodLabels(applicationName));
        }
    }

    @Override
    public List<ApplicationPodStatusView> getPodStatuses(Environment environment, String namespace, String applicationName) {
        return listApplicationPods(environment, namespace, applicationName).stream()
                .map(this::toView)
                .toList();
    }

    @Override
    public List<ApplicationEventView> getEvents(Environment environment,
                                                String namespace,
                                                String applicationName,
                                                Instant since,
                                                int limit) {
        Set<String> podNames = listApplicationPods(environment, namespace, applicationName)
                .stream()
                .map(pod -> pod.getMetadata() != null ? pod.getMetadata().getName() : null)
                .filter(StringUtils::isNotBlank)
                .collect(Collectors.toCollection(HashSet::new));

        var client = clientPool.get(environment.getKubernetesApiServer());
        return client.events().v1().events()
                .inNamespace(namespace)
                .list()
                .getItems()
                .stream()
                .filter(event -> isApplicationEvent(event, applicationName, podNames))
                .map(this::toEventView)
                .filter(event -> event.time() != null)
                .filter(event -> since == null || !event.time().isBefore(since))
                .sorted(Comparator.comparingLong((ApplicationEventView event) -> event.time().toEpochMilli()).reversed())
                .limit(limit)
                .toList();
    }

    private static final String STATUS_EVENT = "status";

    @Override
    public AutoCloseable watchPodStatuses(Environment environment, String namespace, String applicationName, EventStreamSink sink) {
        KubernetesStreamHandle handle = new KubernetesStreamHandle();
        if (informerManager != null) {
            Optional<AutoCloseable> subscription = informerManager.subscribeApplicationPods(
                    environment,
                    namespace,
                    applicationName,
                    pods -> {
                        if (!handle.isOpen(sink)) {
                            handle.close();
                            return;
                        }
                        try {
                            List<ApplicationPodStatusView> views = pods.stream().map(this::toView).toList();
                            sendPodStatusSnapshot(sink, views);
                        } catch (IOException _) {
                            handle.close();
                        }
                    },
                    () -> {
                        if (handle.isOpen(sink)) {
                            closeQuietly(sink, handle);
                        }
                    }
            );
            if (subscription.isPresent()) {
                handle.add(subscription.get());
                return handle;
            }
        }
        Thread.startVirtualThread(() -> {
            KubernetesClient client = null;
            try {
                client = KubernetesClients.from(environment.getKubernetesApiServer());
                watchPodStatuses(client, namespace, applicationName, sink, handle);
            } catch (Exception exception) {
                log.error("Failed to start pod status watch for {}/{}", namespace, applicationName, exception);
                if (client != null) {
                    handle.add(client);
                }
                closeQuietly(sink, handle);
            }
        });
        return handle;
    }

    void watchPodStatuses(
            KubernetesClient client,
            String namespace,
            String applicationName,
            EventStreamSink sink,
            KubernetesStreamHandle handle
    ) {
        handle.add(client);
        Map<String, ApplicationPodStatusView> state = new ConcurrentHashMap<>();
        try {
            var podsResource = client.pods()
                    .inNamespace(namespace)
                    .withLabel(APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name())
                    .withLabel(APPLICATION_NAME_LABEL, applicationName);

            PodList initial = podsResource.list();
            if (initial != null && initial.getItems() != null) {
                for (Pod pod : initial.getItems()) {
                    state.put(pod.getMetadata().getName(), toView(pod));
                }
            }
            if (!handle.isOpen(sink)) {
                handle.close();
                return;
            }
            sendPodStatusSnapshot(sink, state.values());

            // Watching from the list's resourceVersion avoids missing events between list and watch,
            // and stops Kubernetes from replaying the initial pods a second time.
            String resourceVersion = (initial == null || initial.getMetadata() == null)
                    ? null
                    : initial.getMetadata().getResourceVersion();
            Watch watch = podsResource.watch(
                    new ListOptionsBuilder().withResourceVersion(resourceVersion).build(),
                    new Watcher<>() {
                        @Override
                        public void eventReceived(Action action, Pod pod) {
                            if (!handle.isOpen(sink)) {
                                return;
                            }
                            String podName = pod.getMetadata().getName();
                            switch (action) {
                                case ADDED, MODIFIED -> state.put(podName, toView(pod));
                                case DELETED -> state.remove(podName);
                                default -> {
                                    return;
                                }
                            }
                            try {
                                sendPodStatusSnapshot(sink, state.values());
                            } catch (IOException _) {
                                handle.close();
                            }
                        }

                        @Override
                        public void onClose(WatcherException cause) {
                            if (!handle.isOpen(sink)) {
                                return;
                            }
                            if (cause != null) {
                                log.info("Pod watch closed for {}/{}: {}", namespace, applicationName, cause.getMessage());
                            }
                            // Ending the response without an "end" event lets EventSource reconnect
                            // and resume from a fresh snapshot.
                            closeQuietly(sink, handle);
                        }
                    }
            );
            handle.add(watch);
        } catch (Exception exception) {
            log.error("Failed to watch pod statuses for {}/{}", namespace, applicationName, exception);
            closeQuietly(sink, handle);
        }
    }

    private void sendPodStatusSnapshot(EventStreamSink sink, Collection<ApplicationPodStatusView> snapshot) throws IOException {
        List<ApplicationPodStatusView> ordered = snapshot.stream()
                .sorted(Comparator.comparing(ApplicationPodStatusView::getName, Comparator.nullsLast(String::compareTo)))
                .toList();
        sink.send(STATUS_EVENT, null, objectMapper.writeValueAsString(ordered));
    }

    private void closeQuietly(EventStreamSink sink, KubernetesStreamHandle handle) {
        try {
            sink.close();
        } catch (IOException _) {
        } finally {
            handle.close();
        }
    }

    private ApplicationPodStatusView toView(Pod pod) {
        var view = new ApplicationPodStatusView();
        view.setName(pod.getMetadata().getName());
        view.setNamespace(pod.getMetadata().getNamespace());
        view.setPodIP(pod.getStatus() != null ? pod.getStatus().getPodIP() : null);
        view.setStatus(pod.getStatus() != null ? pod.getStatus().getPhase() : null);
        view.setNodeName(pod.getSpec() != null ? pod.getSpec().getNodeName() : null);
        view.setRevision(pod.getMetadata() != null && pod.getMetadata().getLabels() != null
                ? pod.getMetadata().getLabels().get("controller-revision-hash")
                : null);
        List<ApplicationPodStatusView.ContainerStatus> containers = new ArrayList<>();
        var containerStatuses = pod.getStatus() != null ? pod.getStatus().getContainerStatuses() : null;
        if (containerStatuses != null) {
            for (var containerStatus : containerStatuses) {
                var container = new ApplicationPodStatusView.ContainerStatus();
                container.setName(containerStatus.getName());
                container.setImage(containerStatus.getImage());
                container.setReady(containerStatus.getReady());
                container.setRestartCount(containerStatus.getRestartCount());
                if (containerStatus.getState() != null && containerStatus.getState().getRunning() != null) {
                    container.setStartedAt(containerStatus.getState().getRunning().getStartedAt());
                }
                container.setReason(resolveContainerReason(containerStatus));
                containers.add(container);
            }
        }
        view.setContainers(containers);
        return view;
    }

    private String resolveContainerReason(ContainerStatus containerStatus) {
        if (containerStatus == null || containerStatus.getState() == null) {
            return null;
        }
        var state = containerStatus.getState();
        if (state.getWaiting() != null) {
            return state.getWaiting().getReason();
        }
        if (state.getTerminated() != null) {
            return state.getTerminated().getReason();
        }
        return null;
    }

    private boolean isApplicationEvent(Event event, String applicationName, Set<String> podNames) {
        return isApplicationObjectReference(event.getRegarding(), applicationName, podNames)
                || isApplicationObjectReference(event.getRelated(), applicationName, podNames);
    }

    private boolean isApplicationObjectReference(ObjectReference reference, String applicationName, Set<String> podNames) {
        if (reference == null || StringUtils.isBlank(reference.getKind()) || StringUtils.isBlank(reference.getName())) {
            return false;
        }
        String kind = reference.getKind();
        String name = reference.getName();
        if ("Pod".equals(kind)) {
            return podNames.contains(name) || name.startsWith(applicationName + "-");
        }
        if ("StatefulSet".equals(kind) || "Service".equals(kind) || "ConfigMap".equals(kind)) {
            return applicationName.equals(name);
        }
        if ("IngressRoute".equals(kind)) {
            return applicationName.equals(name) || name.startsWith(applicationName + "-");
        }
        return false;
    }

    private ApplicationEventView toEventView(Event event) {
        ObjectReference reference = event.getRegarding();
        String resourceKind = reference != null ? reference.getKind() : null;
        String resourceName = reference != null ? reference.getName() : null;
        return new ApplicationEventView(
                eventInstant(event),
                event.getType(),
                resourceKind,
                resourceName,
                event.getReason(),
                event.getNote(),
                eventCount(event)
        );
    }

    private Integer eventCount(Event event) {
        if (event.getSeries() != null && event.getSeries().getCount() != null) {
            return event.getSeries().getCount();
        }
        if (event.getDeprecatedCount() != null) {
            return event.getDeprecatedCount();
        }
        return 1;
    }

    private Instant eventInstant(Event event) {
        Instant seriesTime = event.getSeries() != null ? parseMicroTime(event.getSeries().getLastObservedTime()) : null;
        if (seriesTime != null) {
            return seriesTime;
        }
        Instant eventTime = parseMicroTime(event.getEventTime());
        if (eventTime != null) {
            return eventTime;
        }
        Instant deprecatedLastTimestamp = parseKubernetesInstant(event.getDeprecatedLastTimestamp());
        if (deprecatedLastTimestamp != null) {
            return deprecatedLastTimestamp;
        }
        return event.getMetadata() != null ? parseKubernetesInstant(event.getMetadata().getCreationTimestamp()) : null;
    }

    private Instant parseMicroTime(MicroTime microTime) {
        return microTime != null ? parseKubernetesInstant(microTime.getTime()) : null;
    }

    @Override
    public void restartPod(Environment environment, String namespace, String podName) {
        clientPool.get(environment.getKubernetesApiServer())
                .pods().inNamespace(namespace).withName(podName).delete();
    }

    @Override
    public void rolloutRestart(Environment environment, String namespace, String applicationName) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        var statefulSet = client.apps().statefulSets()
                .inNamespace(namespace)
                .withName(applicationName)
                .get();
        if (statefulSet == null) {
            return;
        }
        // Truncate to the minute so concurrent triggers within the same minute (e.g. two app instances both
        // running the scheduled-restart scan) write an identical annotation value. Kubernetes then sees an empty
        // diff for the later writes, keeping the pod-template hash stable and rolling the StatefulSet only once.
        String restartedAt = Instant.now().truncatedTo(ChronoUnit.MINUTES).toString();
        client.apps().statefulSets().inNamespace(namespace).withName(applicationName)
                .edit(target -> {
                    KubernetesRollouts.resetPartition(target);
                    var template = target.getSpec().getTemplate();
                    if (template.getMetadata() == null) {
                        template.setMetadata(new ObjectMeta());
                    }
                    Map<String, String> annotations = template.getMetadata().getAnnotations();
                    if (annotations == null) {
                        annotations = new LinkedHashMap<>();
                        template.getMetadata().setAnnotations(annotations);
                    }
                    annotations.put(RESTARTED_AT_ANNOTATION, restartedAt);
                    return target;
                });
        // A not-ready pod would block the OrderedReady rollout the annotation just triggered — and a
        // scheduled restart has nothing watching for convergence, so a stuck one would go unnoticed.
        // Deleting it is also the restart the pod itself needs (it resets the CrashLoop backoff).
        RolloutUnsticker.deleteRolloutBlockingPods(client, namespace, applicationPodLabels(applicationName));
        log.info("Triggered rolling restart for {}/{}", namespace, applicationName);
    }

    @Override
    public String findInternalServiceDomain(Environment environment, String namespace, String applicationName) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        var services = client.services().inNamespace(namespace).withLabel(APPLICATION_NAME_LABEL, applicationName).list().getItems();
        if (services.isEmpty()) {
            return null;
        }
        var service = services.getFirst();
        return String.format(CLUSTER_DOMAIN_FORMAT,
                service.getMetadata().getName(),
                service.getMetadata().getNamespace(),
                CLUSTER_SUFFIX);
    }

    @Override
    public String findCurrentImage(Environment environment, String namespace, String applicationName) {
        StatefulSet statefulSet;
        if (informerManager != null) {
            statefulSet = switch (informerManager.findApplicationStatefulSet(environment, namespace, applicationName)) {
                case CacheLookup.Hit<StatefulSet> hit -> hit.value();
                case CacheLookup.Absent<StatefulSet> _ -> null;
                case CacheLookup.Unavailable<StatefulSet> _ -> fetchStatefulSetDirect(environment, namespace, applicationName);
            };
        } else {
            statefulSet = fetchStatefulSetDirect(environment, namespace, applicationName);
        }
        return extractContainerImage(statefulSet, applicationName);
    }

    @Override
    public String snapshotDeployedImage(Environment environment, String namespace, String applicationName) {
        return extractContainerImage(fetchStatefulSetDirect(environment, namespace, applicationName), applicationName);
    }

    private String extractContainerImage(StatefulSet statefulSet, String applicationName) {
        if (statefulSet == null
                || statefulSet.getSpec() == null
                || statefulSet.getSpec().getTemplate() == null
                || statefulSet.getSpec().getTemplate().getSpec() == null) {
            return null;
        }
        var containers = statefulSet.getSpec().getTemplate().getSpec().getContainers();
        if (containers == null) {
            return null;
        }
        return containers.stream()
                .filter(container -> applicationName.equals(container.getName()))
                .map(container -> container.getImage())
                .findFirst()
                .orElseGet(() -> containers.isEmpty() ? null : containers.getFirst().getImage());
    }

    private static final Set<String> FATAL_WAITING_REASONS =
            Set.of("ImagePullBackOff", "ErrImagePull", "CrashLoopBackOff");

    private record ResolvedStatefulSet(StatefulSet statefulSet, boolean fromCache) {
    }

    @Override
    public WorkloadBaseline getWorkloadBaseline(Environment environment, String namespace, String applicationName) {
        StatefulSet existing = fetchStatefulSetDirect(environment, namespace, applicationName);
        if (existing == null || existing.getSpec() == null || existing.getStatus() == null) {
            return null;
        }
        int specReplicas = existing.getSpec().getReplicas() == null ? 0 : existing.getSpec().getReplicas();
        int readyReplicas = existing.getStatus().getReadyReplicas() == null ? 0 : existing.getStatus().getReadyReplicas();
        return new WorkloadBaseline(
                specReplicas,
                readyReplicas,
                existing.getStatus().getCurrentRevision(),
                existing.getStatus().getUpdateRevision(),
                extractContainerImage(existing, applicationName));
    }

    @Override
    public DeploymentHealth getDeploymentHealth(Environment environment,
                                                String namespace,
                                                String applicationName,
                                                String pipelineId,
                                                RolloutState rolloutState) {
        ResolvedStatefulSet resolved = resolveStatefulSetForHealth(
                environment, namespace, applicationName, pipelineId, rolloutState);
        StatefulSet statefulSet = resolved.statefulSet();
        if (statefulSet == null) {
            return new DeploymentHealth(true, RolloutProgress.IN_PROGRESS, null, null, null, null);
        }

        Integer desiredReplicas = statefulSet.getSpec() != null ? statefulSet.getSpec().getReplicas() : null;
        var status = statefulSet.getStatus();
        Integer readyReplicas = status != null ? status.getReadyReplicas() : null;
        Integer updatedReplicas = status != null ? status.getUpdatedReplicas() : null;
        Long generation = statefulSet.getMetadata() != null ? statefulSet.getMetadata().getGeneration() : null;
        Long observedGeneration = status != null ? status.getObservedGeneration() : null;
        String currentRevision = status != null ? status.getCurrentRevision() : null;
        String updateRevision = status != null ? status.getUpdateRevision() : null;

        int desired = desiredReplicas == null ? 0 : desiredReplicas;
        int ready = readyReplicas == null ? 0 : readyReplicas;
        int updated = updatedReplicas == null ? 0 : updatedReplicas;
        boolean generationObserved = generation == null
                || (observedGeneration != null && observedGeneration >= generation);

        if (rolloutState == null || rolloutState.isFullRollout()) {
            if (generationObserved && updated == desired && ready == desired) {
                return new DeploymentHealth(false, RolloutProgress.CONVERGED, desiredReplicas, readyReplicas, null, null);
            }
        } else if (rolloutState.isAborting()) {
            boolean revisionRestored = StringUtils.isNotBlank(rolloutState.previousRevision())
                    && rolloutState.previousRevision().equals(currentRevision)
                    && rolloutState.previousRevision().equals(updateRevision);
            boolean imageRestored = StringUtils.isNotBlank(rolloutState.previousArtifact())
                    && rolloutState.previousArtifact().equals(extractContainerImage(statefulSet, applicationName))
                    && (StringUtils.isBlank(updateRevision) || updateRevision.equals(currentRevision));
            boolean abortComplete = generationObserved && statefulSetPartition(statefulSet) == 0
                    && updated == desired && ready == desired
                    && (revisionRestored || imageRestored);
            if (abortComplete) {
                return new DeploymentHealth(false, RolloutProgress.CONVERGED, desiredReplicas, readyReplicas, null, null);
            }
        } else if (rolloutState.isCanaryStep()) {
            boolean noRevisionDiff = generationObserved && desired > 0
                    && StringUtils.isNotBlank(currentRevision)
                    && currentRevision.equals(updateRevision)
                    && updated == desired && ready == desired;
            if (noRevisionDiff) {
                return new DeploymentHealth(false, RolloutProgress.NO_CHANGE, desiredReplicas, readyReplicas, null, null);
            }
        }

        Instant annotatedRolloutStartedAt = annotatedRolloutStartedAt(statefulSet);
        boolean needPods = generationObserved || annotatedRolloutStartedAt == null;
        List<Pod> pods = List.of();
        boolean podsFromCache = false;
        if (needPods) {
            if (resolved.fromCache() && informerManager != null) {
                Optional<List<Pod>> cachedPods = informerManager.listApplicationPods(environment, namespace, applicationName);
                if (cachedPods.isPresent()) {
                    pods = cachedPods.get();
                    podsFromCache = true;
                } else {
                    pods = fetchApplicationPodsDirect(environment, namespace, applicationName);
                }
            } else {
                pods = fetchApplicationPodsDirect(environment, namespace, applicationName);
            }
        }

        String failureReason = generationObserved
                ? findFatalPodWaitingReason(pods, updateRevision)
                : null;
        if (failureReason != null && podsFromCache) {
            pods = fetchApplicationPodsDirect(environment, namespace, applicationName);
            failureReason = findFatalPodWaitingReason(pods, updateRevision);
        }

        RolloutProgress progress = RolloutProgress.IN_PROGRESS;
        if (rolloutState != null && rolloutState.isCanaryStep() && generationObserved && failureReason == null) {
            int expectedPartition = KubernetesRollouts.partitionOf(rolloutState);
            boolean stepConverged = areCanaryPodsConverged(
                    pods, desired, expectedPartition, rolloutState.previousRevision(), updateRevision);
            if (stepConverged && podsFromCache) {
                pods = fetchApplicationPodsDirect(environment, namespace, applicationName);
                stepConverged = areCanaryPodsConverged(
                        pods, desired, expectedPartition, rolloutState.previousRevision(), updateRevision);
            }
            if (stepConverged) {
                progress = RolloutProgress.STEP_CONVERGED;
            }
        }

        Instant notReadySince = annotatedRolloutStartedAt != null
                ? annotatedRolloutStartedAt
                : findOldestNotReadyPodTime(pods).orElse(null);

        return new DeploymentHealth(false, progress, desiredReplicas, readyReplicas, failureReason, notReadySince);
    }

    private boolean areCanaryPodsConverged(List<Pod> pods,
                                           int desired,
                                           int partition,
                                           String previousRevision,
                                           String updateRevision) {
        if (desired <= 0 || StringUtils.isBlank(updateRevision) || pods.size() < desired) {
            return false;
        }
        Map<Integer, Pod> byOrdinal = new LinkedHashMap<>();
        for (Pod pod : pods) {
            if (PodStates.isTerminating(pod)) {
                return false;
            }
            int ordinal = RolloutUnsticker.parsePodOrdinal(pod.getMetadata() != null ? pod.getMetadata().getName() : null);
            if (ordinal >= 0 && ordinal < desired) {
                byOrdinal.put(ordinal, pod);
            }
        }
        if (byOrdinal.size() < desired) {
            return false;
        }
        for (int ordinal = 0; ordinal < desired; ordinal++) {
            Pod pod = byOrdinal.get(ordinal);
            if (pod == null || !PodStates.isRunningAndReady(pod)) {
                return false;
            }
            if (ordinal >= partition) {
                if (!PodStates.isAtRevision(pod, updateRevision)) {
                    return false;
                }
            } else if (StringUtils.isNotBlank(previousRevision)) {
                if (!PodStates.isAtRevision(pod, previousRevision)) {
                    return false;
                }
            } else if (PodStates.isAtRevision(pod, updateRevision)) {
                return false;
            }
        }
        return true;
    }

    @Override
    public void applyRolloutStep(Environment environment,
                                 String namespace,
                                 String applicationName,
                                 String pipelineId,
                                 RolloutState nextState) {
        if (nextState == null) {
            throw new IllegalArgumentException("Rollout state is required");
        }
        if (nextState.isAborting()) {
            abortCanaryRollout(environment, namespace, applicationName, pipelineId, nextState);
            return;
        }
        int newPartition = KubernetesRollouts.partitionOf(nextState);
        var client = clientPool.get(environment.getKubernetesApiServer());
        StatefulSet existing = client.apps().statefulSets().inNamespace(namespace).withName(applicationName).get();
        if (existing == null) {
            throw new IllegalStateException("StatefulSet not found: " + namespace + "/" + applicationName);
        }
        client.apps().statefulSets()
                .inNamespace(namespace)
                .withName(applicationName)
                .edit(target -> {
                    ensureRolloutAnnotations(target, pipelineId);
                    KubernetesRollouts.applyPartition(target, newPartition);
                    return target;
                });
        RolloutUnsticker.deleteRolloutBlockingPods(client, namespace, applicationPodLabels(applicationName), newPartition);
    }

    /**
     * Aborts a canary rollout by restoring the full baseline {@link PodTemplateSpec} from its
     * {@link ControllerRevision} (matching {@code kubectl rollout undo} semantics so healthy baseline pods are
     * never churned into a hybrid "old image + new config" revision). Falls back to restoring only the container
     * image if the revision was already pruned (404).
     */
    private void abortCanaryRollout(Environment environment,
                                    String namespace,
                                    String applicationName,
                                    String pipelineId,
                                    RolloutState nextState) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        StatefulSet existing = client.apps().statefulSets().inNamespace(namespace).withName(applicationName).get();
        if (existing == null) {
            throw new IllegalStateException("StatefulSet not found: " + namespace + "/" + applicationName);
        }

        PodTemplateSpec baselineTemplate = loadBaselinePodTemplate(client, namespace, existing, nextState.previousRevision());
        if (baselineTemplate == null && StringUtils.isBlank(nextState.previousArtifact())) {
            throw new IllegalStateException("Baseline revision and previous image are not available for abort");
        }

        client.apps().statefulSets()
                .inNamespace(namespace)
                .withName(applicationName)
                .edit(target -> {
                    ensureRolloutAnnotations(target, pipelineId);
                    KubernetesRollouts.resetPartition(target);
                    if (baselineTemplate != null) {
                        target.getSpec().setTemplate(baselineTemplate);
                    } else {
                        log.warn("ControllerRevision {} not found for {}/{}; falling back to image-only abort restore",
                                nextState.previousRevision(), namespace, applicationName);
                        Container container = KubernetesRuntimeSpecs.findApplicationContainer(target, applicationName);
                        if (container == null) {
                            throw new IllegalStateException("Application container not found in StatefulSet: " + applicationName);
                        }
                        container.setImage(nextState.previousArtifact());
                    }
                    return target;
                });
        RolloutUnsticker.deleteRolloutBlockingPods(client, namespace, applicationPodLabels(applicationName), 0);
    }

    private PodTemplateSpec loadBaselinePodTemplate(KubernetesClient client,
                                                    String namespace,
                                                    StatefulSet statefulSet,
                                                    String previousRevision) {
        if (StringUtils.isBlank(previousRevision)) {
            return null;
        }
        ControllerRevision revision;
        try {
            revision = client.resources(ControllerRevision.class)
                    .inNamespace(namespace)
                    .withName(previousRevision)
                    .get();
        } catch (KubernetesClientException exception) {
            if (exception.getCode() == 404) {
                return null;
            }
            throw exception;
        }
        if (revision == null || revision.getData() == null) {
            return null;
        }
        if (!isOwnedByStatefulSet(revision, statefulSet)) {
            log.warn("ControllerRevision {} in namespace {} is not owned by StatefulSet {}",
                    previousRevision, namespace, statefulSet.getMetadata() != null ? statefulSet.getMetadata().getName() : "");
            return null;
        }
        return extractPodTemplateFromRevision(revision);
    }

    private boolean isOwnedByStatefulSet(ControllerRevision revision, StatefulSet statefulSet) {
        if (revision.getMetadata() == null
                || revision.getMetadata().getOwnerReferences() == null
                || revision.getMetadata().getOwnerReferences().isEmpty()) {
            return true;
        }
        String expectedUid = statefulSet.getMetadata() != null ? statefulSet.getMetadata().getUid() : null;
        String expectedName = statefulSet.getMetadata() != null ? statefulSet.getMetadata().getName() : null;
        return revision.getMetadata().getOwnerReferences().stream()
                .filter(ref -> "StatefulSet".equals(ref.getKind()))
                .anyMatch(ref -> StringUtils.isNotBlank(expectedUid)
                        ? expectedUid.equals(ref.getUid())
                        : Objects.equals(expectedName, ref.getName()));
    }

    @SuppressWarnings("unchecked")
    static PodTemplateSpec extractPodTemplateFromRevision(ControllerRevision revision) {
        if (revision == null || revision.getData() == null) {
            return null;
        }
        Map<String, Object> dataMap = Serialization.jsonMapper().convertValue(revision.getData(), Map.class);
        if (dataMap == null) {
            return null;
        }
        Object specObj = dataMap.get("spec");
        if (!(specObj instanceof Map<?, ?> specMap)) {
            return null;
        }
        Object templateObj = specMap.get("template");
        if (!(templateObj instanceof Map<?, ?> rawTemplate)) {
            return null;
        }
        Map<String, Object> cleaned = new LinkedHashMap<>();
        for (Map.Entry<?, ?> entry : rawTemplate.entrySet()) {
            if ("$patch".equals(entry.getKey())) {
                continue;
            }
            cleaned.put(String.valueOf(entry.getKey()), entry.getValue());
        }
        return Serialization.jsonMapper().convertValue(cleaned, PodTemplateSpec.class);
    }

    private void ensureRolloutAnnotations(StatefulSet target, String pipelineId) {
        if (target.getMetadata() == null) {
            target.setMetadata(new ObjectMeta());
        }
        Map<String, String> annotations = target.getMetadata().getAnnotations();
        if (annotations == null) {
            annotations = new LinkedHashMap<>();
            target.getMetadata().setAnnotations(annotations);
        }
        annotations.put(StatefulSetProcessor.ROLLOUT_STARTED_AT_ANNOTATION, Instant.now().toString());
        if (StringUtils.isNotBlank(pipelineId)) {
            annotations.put(StatefulSetProcessor.PIPELINE_ID_ANNOTATION, pipelineId);
        }
    }

    /**
     * Reads the StatefulSet from the local informer when live and already reflecting {@code expectedPipelineId}
     * (and the expected partition for canary steps); falls back to a direct APIServer read on a cache miss,
     * an aborting rollout, or a stale pipeline/partition snapshot.
     */
    private ResolvedStatefulSet resolveStatefulSetForHealth(Environment environment,
                                                            String namespace,
                                                            String applicationName,
                                                            String expectedPipelineId,
                                                            RolloutState rolloutState) {
        boolean bypassCache = rolloutState != null && rolloutState.isAborting();
        if (!bypassCache && informerManager != null && StringUtils.isNotBlank(expectedPipelineId)) {
            CacheLookup<StatefulSet> lookup = informerManager.findApplicationStatefulSet(
                    environment, namespace, applicationName);
            if (lookup instanceof CacheLookup.Hit<StatefulSet> hit) {
                StatefulSet cached = hit.value();
                boolean partitionMatches = rolloutState == null
                        || statefulSetPartition(cached) == KubernetesRollouts.partitionOf(rolloutState);
                if (expectedPipelineId.equals(statefulSetPipelineId(cached)) && partitionMatches) {
                    return new ResolvedStatefulSet(cached, true);
                }
            }
        }
        return new ResolvedStatefulSet(fetchStatefulSetDirect(environment, namespace, applicationName), false);
    }

    private int statefulSetPartition(StatefulSet statefulSet) {
        if (statefulSet == null
                || statefulSet.getSpec() == null
                || statefulSet.getSpec().getUpdateStrategy() == null
                || statefulSet.getSpec().getUpdateStrategy().getRollingUpdate() == null
                || statefulSet.getSpec().getUpdateStrategy().getRollingUpdate().getPartition() == null) {
            return 0;
        }
        return statefulSet.getSpec().getUpdateStrategy().getRollingUpdate().getPartition();
    }

    private StatefulSet fetchStatefulSetDirect(Environment environment, String namespace, String applicationName) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        return client.apps().statefulSets()
                .inNamespace(namespace)
                .withName(applicationName)
                .get();
    }

    private List<Pod> listApplicationPods(Environment environment, String namespace, String applicationName) {
        if (informerManager != null) {
            Optional<List<Pod>> cached = informerManager.listApplicationPods(environment, namespace, applicationName);
            if (cached.isPresent()) {
                return cached.get();
            }
        }
        return fetchApplicationPodsDirect(environment, namespace, applicationName);
    }

    private List<Pod> fetchApplicationPodsDirect(Environment environment, String namespace, String applicationName) {
        var client = clientPool.get(environment.getKubernetesApiServer());
        return client.pods()
                .inNamespace(namespace)
                .withLabel(APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name())
                .withLabel(APPLICATION_NAME_LABEL, applicationName)
                .list()
                .getItems();
    }

    private String statefulSetPipelineId(StatefulSet statefulSet) {
        if (statefulSet == null || statefulSet.getMetadata() == null || statefulSet.getMetadata().getAnnotations() == null) {
            return null;
        }
        return statefulSet.getMetadata().getAnnotations().get(StatefulSetProcessor.PIPELINE_ID_ANNOTATION);
    }

    private Instant annotatedRolloutStartedAt(StatefulSet statefulSet) {
        String rolloutStartedAt = statefulSet.getMetadata() != null
                && statefulSet.getMetadata().getAnnotations() != null
                ? statefulSet.getMetadata().getAnnotations().get(StatefulSetProcessor.ROLLOUT_STARTED_AT_ANNOTATION)
                : null;
        return parseKubernetesInstant(rolloutStartedAt);
    }

    private Optional<Instant> findOldestNotReadyPodTime(List<Pod> pods) {
        return pods.stream()
                .map(this::notReadySince)
                .filter(Objects::nonNull)
                .min(Comparator.naturalOrder());
    }

    private Instant notReadySince(Pod pod) {
        if (pod.getStatus() == null || pod.getStatus().getConditions() == null) {
            return podCreationTime(pod);
        }
        PodCondition readyCondition = pod.getStatus().getConditions().stream()
                .filter(condition -> "Ready".equals(condition.getType()))
                .findFirst()
                .orElse(null);
        if (readyCondition == null || "True".equalsIgnoreCase(readyCondition.getStatus())) {
            return null;
        }
        Instant lastTransitionTime = parseKubernetesInstant(readyCondition.getLastTransitionTime());
        return lastTransitionTime != null ? lastTransitionTime : podCreationTime(pod);
    }

    private Instant podCreationTime(Pod pod) {
        return pod.getMetadata() == null ? null : parseKubernetesInstant(pod.getMetadata().getCreationTimestamp());
    }

    private Instant parseKubernetesInstant(String value) {
        if (StringUtils.isBlank(value)) {
            return null;
        }
        try {
            return Instant.parse(value);
        } catch (DateTimeParseException exception) {
            log.debug("Failed to parse Kubernetes timestamp: {}", value, exception);
            return null;
        }
    }

    private String findFatalPodWaitingReason(List<Pod> pods, String updateRevision) {
        for (Pod pod : pods) {
            if (PodStates.isTerminating(pod)) {
                continue;
            }
            // A pod still on an old revision is what this rollout replaces, not evidence that the new
            // version failed — a crash-looping leftover from a previous release must not fail the
            // fresh rollout. Only pods created from the update revision can condemn it.
            if (StringUtils.isNotBlank(updateRevision) && !PodStates.isAtRevision(pod, updateRevision)) {
                continue;
            }
            if (pod.getStatus() == null || pod.getStatus().getContainerStatuses() == null) {
                continue;
            }
            for (var containerStatus : pod.getStatus().getContainerStatuses()) {
                var state = containerStatus.getState();
                if (state != null && state.getWaiting() != null) {
                    String reason = state.getWaiting().getReason();
                    if (reason != null && FATAL_WAITING_REASONS.contains(reason)) {
                        return reason + " (" + pod.getMetadata().getName() + ")";
                    }
                }
            }
        }
        return null;
    }

    private Map<String, String> applicationPodLabels(String applicationName) {
        return Map.of(APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name(),
                APPLICATION_NAME_LABEL, applicationName);
    }
}
