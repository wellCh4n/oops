package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationWorkloadEvent;
import com.github.wellch4n.oops.domain.shared.OopsTypes;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesExpertConfigs;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesRuntimeSpecs;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PodStates;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.informers.ResourceEventHandler;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import io.fabric8.kubernetes.client.informers.cache.Cache;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.Executor;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import java.util.function.Supplier;
import org.apache.commons.lang3.StringUtils;

/**
 * Owns the application-domain informers for a single environment:
 * <ul>
 *   <li>Application Pods ({@code oops.type=APPLICATION}, cluster-wide, indexed by {@code namespace/app})</li>
 *   <li>Application StatefulSets ({@code oops.type=APPLICATION}, cluster-wide, keyed by {@code namespace/name})</li>
 * </ul>
 */
final class ApplicationInformers {

    private static final Set<String> FATAL_WAITING_REASONS =
            Set.of("ImagePullBackOff", "ErrImagePull", "CrashLoopBackOff");

    private final String environmentName;
    private final SharedIndexInformer<Pod> applicationPods;
    private final SharedIndexInformer<StatefulSet> applicationStatefulSets;
    private final Executor dispatchExecutor;
    private final EnvironmentInformerBundle.LifecycleHooks hooks;
    private final AtomicBoolean closed;
    private final SubscriberRegistry<AppPodSubscriber> podSubscribers;

    ApplicationInformers(
            String environmentName,
            SharedIndexInformer<Pod> applicationPods,
            SharedIndexInformer<StatefulSet> applicationStatefulSets,
            Executor dispatchExecutor,
            EnvironmentInformerBundle.LifecycleHooks hooks,
            AtomicBoolean closed
    ) {
        this.environmentName = environmentName;
        this.applicationPods = applicationPods;
        this.applicationStatefulSets = applicationStatefulSets;
        this.dispatchExecutor = dispatchExecutor;
        this.hooks = hooks;
        this.closed = closed;
        this.podSubscribers = new SubscriberRegistry<>(dispatchExecutor, closed);
    }

    static ApplicationInformers create(
            String environmentName,
            KubernetesClient client,
            Executor dispatchExecutor,
            EnvironmentInformerBundle.LifecycleHooks hooks,
            AtomicBoolean closed
    ) {
        SharedIndexInformer<Pod> appPods = client.pods()
                .inAnyNamespace()
                .withLabel(InformerSupport.APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name())
                .runnableInformer(0L)
                .itemStore(InformerSupport.trimmingItemStore(InformerSupport::trimPodForCache))
                .addIndexers(Map.of(InformerSupport.APP_KEY_INDEX, InformerSupport::indexApplicationPod));

        SharedIndexInformer<StatefulSet> appStatefulSets = client.apps().statefulSets()
                .inAnyNamespace()
                .withLabel(InformerSupport.APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name())
                .runnableInformer(0L)
                .itemStore(InformerSupport.trimmingItemStore(InformerSupport::trimStatefulSetForCache));

        return new ApplicationInformers(environmentName, appPods, appStatefulSets, dispatchExecutor, hooks, closed);
    }

    void wireAndStart() {
        wirePods();
        wireStatefulSets();
    }

    boolean hasStoppedInformer() {
        return InformerSupport.isStopped(applicationPods) || InformerSupport.isStopped(applicationStatefulSets);
    }

    boolean hasActiveSubscribers() {
        return podSubscribers.hasActiveSubscribers();
    }

    Optional<List<Pod>> listPods(String namespace, String applicationName) {
        if (!InformerSupport.isLive(applicationPods, closed)) {
            return Optional.empty();
        }
        return Optional.of(readPods(namespace, applicationName));
    }

    Optional<StatefulSet> findStatefulSet(String namespace, String applicationName) {
        if (!InformerSupport.isLive(applicationStatefulSets, closed)) {
            return Optional.empty();
        }
        StatefulSet statefulSet = applicationStatefulSets.getStore()
                .getByKey(Cache.namespaceKeyFunc(namespace, applicationName));
        return Optional.ofNullable(statefulSet);
    }

    boolean isStatefulSetLive() {
        return InformerSupport.isLive(applicationStatefulSets, closed);
    }

    Optional<AutoCloseable> subscribePods(
            String namespace,
            String applicationName,
            Consumer<List<Pod>> onSnapshot,
            Runnable onUnavailable
    ) {
        String key = InformerSupport.appKey(namespace, applicationName);
        AppPodSubscriber subscriber = new AppPodSubscriber(key, onSnapshot, onUnavailable);
        return podSubscribers.register(
                key,
                subscriber,
                () -> InformerSupport.isLive(applicationPods, closed),
                registered -> registered.deliverCurrent(() -> readPods(namespace, applicationName)));
    }

    void close() {
        podSubscribers.notifyAllUnavailable();
        InformerSupport.stopQuietly(applicationPods);
        InformerSupport.stopQuietly(applicationStatefulSets);
    }

    private void wirePods() {
        if (applicationPods == null) {
            return;
        }
        applicationPods.exceptionHandler(InformerSupport.exceptionHandler(environmentName, "application-pods", closed));
        applicationPods.addEventHandler(new ResourceEventHandler<>() {
            @Override
            public void onAdd(Pod pod) {
                notifyPodChange(pod);
                if (applicationPods.hasSynced() && hasFatalWaitingReason(pod)) {
                    emitWorkloadEvent(pod);
                }
            }

            @Override
            public void onUpdate(Pod oldPod, Pod newPod) {
                notifyPodChange(newPod);
                if (!hasFatalWaitingReason(oldPod) && hasFatalWaitingReason(newPod)) {
                    emitWorkloadEvent(newPod);
                }
            }

            @Override
            public void onDelete(Pod pod, boolean deletedFinalStateUnknown) {
                notifyPodChange(pod);
            }
        });
        var stopped = applicationPods.stopped();
        if (stopped != null) {
            stopped.whenComplete((_, _) -> podSubscribers.notifyAllUnavailable());
        }
        applicationPods.start();
    }

    private void wireStatefulSets() {
        if (applicationStatefulSets == null) {
            return;
        }
        applicationStatefulSets.exceptionHandler(
                InformerSupport.exceptionHandler(environmentName, "application-statefulsets", closed));
        applicationStatefulSets.addEventHandler(new ResourceEventHandler<>() {
            @Override
            public void onAdd(StatefulSet statefulSet) {
                if (applicationStatefulSets.hasSynced() && isRolloutConverged(statefulSet)) {
                    emitWorkloadEvent(statefulSet);
                }
            }

            @Override
            public void onUpdate(StatefulSet oldSts, StatefulSet newSts) {
                boolean wasConverged = isRolloutConverged(oldSts);
                boolean nowConverged = isRolloutConverged(newSts);
                boolean pipelineAnnotationChanged = !Objects.equals(
                        pipelineAnnotation(oldSts), pipelineAnnotation(newSts));
                if ((!wasConverged && nowConverged) || (nowConverged && pipelineAnnotationChanged)) {
                    emitWorkloadEvent(newSts);
                }
                if (hasRuntimeSpecChanged(oldSts, newSts)) {
                    emitRuntimeSpecChangedEvent(newSts);
                }
                if (hasExpertConfigChanged(oldSts, newSts)) {
                    emitExpertConfigChangedEvent(newSts);
                }
            }

            @Override
            public void onDelete(StatefulSet statefulSet, boolean deletedFinalStateUnknown) {
                emitWorkloadEvent(statefulSet);
            }
        });
        applicationStatefulSets.start();
    }

    private void notifyPodChange(Pod pod) {
        if (pod == null || pod.getMetadata() == null) {
            return;
        }
        String namespace = pod.getMetadata().getNamespace();
        String appName = InformerSupport.label(pod, InformerSupport.APPLICATION_NAME_LABEL);
        if (StringUtils.isAnyBlank(namespace, appName)) {
            return;
        }
        String key = InformerSupport.appKey(namespace, appName);
        podSubscribers.dispatchToKey(key, subscriber -> subscriber.deliverCurrent(() -> readPods(namespace, appName)));
    }

    private void emitWorkloadEvent(StatefulSet statefulSet) {
        if (closed.get() || hooks == null || statefulSet == null || statefulSet.getMetadata() == null) {
            return;
        }
        String namespace = statefulSet.getMetadata().getNamespace();
        String name = statefulSet.getMetadata().getName();
        if (StringUtils.isAnyBlank(namespace, name)) {
            return;
        }
        ApplicationWorkloadEvent event = new ApplicationWorkloadEvent(environmentName, namespace, name);
        InformerSupport.dispatch(dispatchExecutor, () -> {
            if (!closed.get()) {
                hooks.onApplicationWorkloadEvent(event);
            }
        });
    }

    private void emitRuntimeSpecChangedEvent(StatefulSet statefulSet) {
        if (closed.get() || hooks == null || statefulSet == null || statefulSet.getMetadata() == null) {
            return;
        }
        String namespace = statefulSet.getMetadata().getNamespace();
        String name = statefulSet.getMetadata().getName();
        if (StringUtils.isAnyBlank(namespace, name)) {
            return;
        }
        String key = InformerSupport.appKey(namespace, name);
        InformerSupport.dispatch(dispatchExecutor, () -> {
            if (closed.get()) {
                return;
            }
            StatefulSet cached = applicationStatefulSets != null && applicationStatefulSets.getStore() != null
                    ? applicationStatefulSets.getStore().getByKey(key)
                    : null;
            StatefulSet source = pickNewerStatefulSet(cached, statefulSet);
            KubernetesRuntimeSpecs.Snapshot snapshot = KubernetesRuntimeSpecs.extract(source);
            if (snapshot == null || source.getMetadata() == null) {
                return;
            }
            ApplicationRuntimeSpecChangedEvent event = new ApplicationRuntimeSpecChangedEvent(
                    environmentName,
                    namespace,
                    name,
                    source.getMetadata().getUid(),
                    source.getMetadata().getGeneration(),
                    snapshot.replicas(),
                    snapshot.cpuRequest(),
                    snapshot.cpuLimit(),
                    snapshot.memoryRequest(),
                    snapshot.memoryLimit()
            );
            hooks.onApplicationRuntimeSpecChanged(event);
        });
    }

    private void emitExpertConfigChangedEvent(StatefulSet statefulSet) {
        if (closed.get() || hooks == null || statefulSet == null || statefulSet.getMetadata() == null) {
            return;
        }
        String namespace = statefulSet.getMetadata().getNamespace();
        String name = statefulSet.getMetadata().getName();
        if (StringUtils.isAnyBlank(namespace, name)) {
            return;
        }
        String key = InformerSupport.appKey(namespace, name);
        InformerSupport.dispatch(dispatchExecutor, () -> {
            if (closed.get()) {
                return;
            }
            StatefulSet cached = applicationStatefulSets != null && applicationStatefulSets.getStore() != null
                    ? applicationStatefulSets.getStore().getByKey(key)
                    : null;
            StatefulSet source = pickNewerStatefulSet(cached, statefulSet);
            KubernetesExpertConfigs.Snapshot snapshot = KubernetesExpertConfigs.extract(source);
            if (snapshot == null || source.getMetadata() == null) {
                return;
            }
            ApplicationExpertConfigChangedEvent event = new ApplicationExpertConfigChangedEvent(
                    environmentName,
                    namespace,
                    name,
                    source.getMetadata().getUid(),
                    source.getMetadata().getGeneration(),
                    snapshot.serviceAccountName(),
                    snapshot.priorityManaged(),
                    snapshot.priority(),
                    snapshot.nodeNamesManaged(),
                    snapshot.nodeNames()
            );
            hooks.onApplicationExpertConfigChanged(event);
        });
    }

    private void emitWorkloadEvent(Pod pod) {
        if (closed.get() || hooks == null || pod == null || pod.getMetadata() == null) {
            return;
        }
        String namespace = pod.getMetadata().getNamespace();
        String appName = InformerSupport.label(pod, InformerSupport.APPLICATION_NAME_LABEL);
        if (StringUtils.isAnyBlank(namespace, appName)) {
            return;
        }
        ApplicationWorkloadEvent event = new ApplicationWorkloadEvent(environmentName, namespace, appName);
        InformerSupport.dispatch(dispatchExecutor, () -> {
            if (!closed.get()) {
                hooks.onApplicationWorkloadEvent(event);
            }
        });
    }

    private List<Pod> readPods(String namespace, String applicationName) {
        List<Pod> pods = applicationPods.getIndexer()
                .byIndex(InformerSupport.APP_KEY_INDEX, InformerSupport.appKey(namespace, applicationName));
        return pods == null ? List.of() : List.copyOf(pods);
    }

    static boolean hasRuntimeSpecChanged(StatefulSet oldSts, StatefulSet newSts) {
        if (oldSts == null || newSts == null) {
            return false;
        }
        KubernetesRuntimeSpecs.Snapshot oldSnapshot = KubernetesRuntimeSpecs.extract(oldSts);
        KubernetesRuntimeSpecs.Snapshot newSnapshot = KubernetesRuntimeSpecs.extract(newSts);
        if (oldSnapshot == null || newSnapshot == null) {
            return false;
        }
        return !oldSnapshot.equals(newSnapshot);
    }

    static boolean hasExpertConfigChanged(StatefulSet oldSts, StatefulSet newSts) {
        if (oldSts == null || newSts == null) {
            return false;
        }
        KubernetesExpertConfigs.Snapshot oldSnapshot = KubernetesExpertConfigs.extract(oldSts);
        KubernetesExpertConfigs.Snapshot newSnapshot = KubernetesExpertConfigs.extract(newSts);
        if (oldSnapshot == null || newSnapshot == null) {
            return false;
        }
        return !oldSnapshot.equals(newSnapshot);
    }

    static boolean isRolloutConverged(StatefulSet statefulSet) {
        if (statefulSet == null) {
            return false;
        }
        Integer desiredReplicas = statefulSet.getSpec() != null ? statefulSet.getSpec().getReplicas() : null;
        var status = statefulSet.getStatus();
        Integer readyReplicas = status != null ? status.getReadyReplicas() : null;
        Integer updatedReplicas = status != null ? status.getUpdatedReplicas() : null;
        Long generation = statefulSet.getMetadata() != null ? statefulSet.getMetadata().getGeneration() : null;
        Long observedGeneration = status != null ? status.getObservedGeneration() : null;

        int desired = desiredReplicas == null ? 0 : desiredReplicas;
        int ready = readyReplicas == null ? 0 : readyReplicas;
        int updated = updatedReplicas == null ? 0 : updatedReplicas;
        boolean generationObserved = generation == null
                || (observedGeneration != null && observedGeneration >= generation);
        return generationObserved && updated == desired && ready == desired;
    }

    static boolean hasFatalWaitingReason(Pod pod) {
        if (pod == null || PodStates.isTerminating(pod)) {
            return false;
        }
        if (pod.getStatus() == null || pod.getStatus().getContainerStatuses() == null) {
            return false;
        }
        for (var containerStatus : pod.getStatus().getContainerStatuses()) {
            var state = containerStatus.getState();
            if (state != null && state.getWaiting() != null) {
                String reason = state.getWaiting().getReason();
                if (reason != null && FATAL_WAITING_REASONS.contains(reason)) {
                    return true;
                }
            }
        }
        return false;
    }

    private static StatefulSet pickNewerStatefulSet(StatefulSet candidate, StatefulSet fallback) {
        if (candidate == null || candidate.getMetadata() == null) {
            return fallback;
        }
        if (fallback == null || fallback.getMetadata() == null) {
            return candidate;
        }
        String candidateUid = candidate.getMetadata().getUid();
        String fallbackUid = fallback.getMetadata().getUid();
        Long candidateGen = candidate.getMetadata().getGeneration();
        Long fallbackGen = fallback.getMetadata().getGeneration();
        if (Objects.equals(candidateUid, fallbackUid) && candidateGen != null && fallbackGen != null) {
            return candidateGen > fallbackGen ? candidate : fallback;
        }
        return fallback;
    }

    private static String pipelineAnnotation(StatefulSet statefulSet) {
        if (statefulSet == null || statefulSet.getMetadata() == null || statefulSet.getMetadata().getAnnotations() == null) {
            return null;
        }
        return statefulSet.getMetadata().getAnnotations().get(StatefulSetProcessor.PIPELINE_ID_ANNOTATION);
    }

    private static final class AppPodSubscriber extends SubscriberRegistry.BaseSubscriber {
        private final Consumer<List<Pod>> onSnapshot;

        AppPodSubscriber(String key, Consumer<List<Pod>> onSnapshot, Runnable onUnavailable) {
            super(key, onUnavailable);
            this.onSnapshot = onSnapshot;
        }

        void deliverCurrent(Supplier<List<Pod>> snapshotSupplier) {
            deliver("Application pod", () -> onSnapshot.accept(snapshotSupplier.get()));
        }
    }
}
