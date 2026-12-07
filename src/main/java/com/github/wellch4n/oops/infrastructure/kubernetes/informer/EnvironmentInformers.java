package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.application.event.ApplicationWorkloadEvent;
import com.github.wellch4n.oops.application.event.PipelineBuildJobEvent;
import com.github.wellch4n.oops.application.port.PipelineJobStatus;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.domain.shared.OopsTypes;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesPipelineJobGateway;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PodStates;
import com.github.wellch4n.oops.infrastructure.kubernetes.task.processor.StatefulSetProcessor;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.HasMetadata;
import io.fabric8.kubernetes.api.model.ObjectMeta;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodSpec;
import io.fabric8.kubernetes.api.model.PodTemplateSpec;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetSpec;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobSpec;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.KubernetesClientException;
import io.fabric8.kubernetes.client.informers.ExceptionHandler;
import io.fabric8.kubernetes.client.informers.ResourceEventHandler;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import io.fabric8.kubernetes.client.informers.cache.BasicItemStore;
import io.fabric8.kubernetes.client.informers.cache.Cache;
import io.fabric8.kubernetes.client.informers.cache.ItemStore;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArraySet;
import java.util.concurrent.Executor;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import java.util.function.Supplier;
import java.util.function.UnaryOperator;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;

/**
 * Owns the long-lived {@link SharedIndexInformer} set for a single {@link Environment} on this server:
 * <ul>
 *   <li>Application Pods ({@code oops.type=APPLICATION}, cluster-wide, indexed by {@code namespace/app})</li>
 *   <li>Application StatefulSets ({@code oops.type=APPLICATION}, cluster-wide, keyed by {@code namespace/name})</li>
 *   <li>Pipeline build Jobs ({@code oops.type=PIPELINE}, scoped to {@code workNamespace}, indexed by {@code oops.pipeline.id})</li>
 *   <li>Pipeline build Pods ({@code oops.type=PIPELINE}, scoped to {@code workNamespace}, indexed by {@code job-name})</li>
 * </ul>
 *
 * <p>All reads check {@link #isLive(SharedIndexInformer)} (running + synced + actively watching) so a disconnected
 * or permission-denied informer never serves stale or empty state; callers fall back to direct API calls instead.
 * All event deliveries and workload notifications dispatch off the Fabric8 informer callback thread onto the
 * provided {@link Executor} so slow receivers or DB work can never stall informer processing.
 */
@Slf4j
final class EnvironmentInformers implements AutoCloseable {

    static final String APPLICATION_TYPE_LABEL = "oops.type";
    static final String APPLICATION_NAME_LABEL = "oops.app.name";
    static final String JOB_NAME_LABEL = "job-name";
    static final String APP_KEY_INDEX = "oopsAppKey";
    static final String PIPELINE_ID_INDEX = "oopsPipelineId";
    static final String JOB_NAME_INDEX = "oopsJobName";
    private static final String LAST_APPLIED_CONFIG_ANNOTATION = "kubectl.kubernetes.io/last-applied-configuration";

    private static final Set<String> FATAL_WAITING_REASONS =
            Set.of("ImagePullBackOff", "ErrImagePull", "CrashLoopBackOff");

    record Fingerprint(String apiServerUrl, String token, String workNamespace) {
        static Fingerprint of(Environment environment) {
            if (environment == null || environment.getKubernetesApiServer() == null) {
                return null;
            }
            String url = environment.getKubernetesApiServer().getUrl();
            if (StringUtils.isBlank(url)) {
                return null;
            }
            String token = environment.getKubernetesApiServer().getToken();
            return new Fingerprint(
                    url.trim(),
                    token == null ? "" : token,
                    StringUtils.trimToEmpty(environment.getWorkNamespace())
            );
        }
    }

    interface LifecycleHooks {
        void onBuildJobEvent(PipelineBuildJobEvent event);

        void onApplicationWorkloadEvent(ApplicationWorkloadEvent event);
    }

    private final String environmentName;
    private final Fingerprint fingerprint;
    private final KubernetesClient client;
    private final SharedIndexInformer<Pod> applicationPods;
    private final SharedIndexInformer<StatefulSet> applicationStatefulSets;
    private final SharedIndexInformer<Job> pipelineJobs;
    private final SharedIndexInformer<Pod> pipelinePods;
    private final Executor dispatchExecutor;
    private final LifecycleHooks hooks;
    private final AtomicBoolean closed = new AtomicBoolean(false);

    private final ConcurrentHashMap<String, Set<AppPodSubscriber>> appPodSubscribers = new ConcurrentHashMap<>();
    private final ConcurrentHashMap<String, Set<PipelinePodSubscriber>> pipelinePodSubscribers = new ConcurrentHashMap<>();

    EnvironmentInformers(
            String environmentName,
            Fingerprint fingerprint,
            KubernetesClient client,
            SharedIndexInformer<Pod> applicationPods,
            SharedIndexInformer<StatefulSet> applicationStatefulSets,
            SharedIndexInformer<Job> pipelineJobs,
            SharedIndexInformer<Pod> pipelinePods,
            Executor dispatchExecutor,
            LifecycleHooks hooks
    ) {
        this.environmentName = environmentName;
        this.fingerprint = fingerprint;
        this.client = client;
        this.applicationPods = applicationPods;
        this.applicationStatefulSets = applicationStatefulSets;
        this.pipelineJobs = pipelineJobs;
        this.pipelinePods = pipelinePods;
        this.dispatchExecutor = dispatchExecutor;
        this.hooks = hooks;
    }

    static EnvironmentInformers startDefault(
            String environmentName,
            Fingerprint fingerprint,
            KubernetesClient client,
            Executor dispatchExecutor,
            LifecycleHooks hooks
    ) {
        SharedIndexInformer<Pod> appPods = client.pods()
                .inAnyNamespace()
                .withLabel(APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name())
                .withIndexers(Map.of(APP_KEY_INDEX, EnvironmentInformers::indexApplicationPod))
                .runnableInformer(0L)
                .itemStore(trimmingItemStore(EnvironmentInformers::trimPodForCache));

        SharedIndexInformer<StatefulSet> appStatefulSets = client.apps().statefulSets()
                .inAnyNamespace()
                .withLabel(APPLICATION_TYPE_LABEL, OopsTypes.APPLICATION.name())
                .runnableInformer(0L)
                .itemStore(trimmingItemStore(EnvironmentInformers::trimStatefulSetForCache));

        SharedIndexInformer<Job> jobs = null;
        SharedIndexInformer<Pod> buildPods = null;
        if (StringUtils.isNotBlank(fingerprint.workNamespace())) {
            String workNamespace = fingerprint.workNamespace();
            jobs = client.batch().v1().jobs()
                    .inNamespace(workNamespace)
                    .withLabel(APPLICATION_TYPE_LABEL, OopsTypes.PIPELINE.name())
                    .withIndexers(Map.of(PIPELINE_ID_INDEX, EnvironmentInformers::indexPipelineJob))
                    .runnableInformer(0L)
                    .itemStore(trimmingItemStore(EnvironmentInformers::trimJobForCache));

            buildPods = client.pods()
                    .inNamespace(workNamespace)
                    .withLabel(APPLICATION_TYPE_LABEL, OopsTypes.PIPELINE.name())
                    .withIndexers(Map.of(JOB_NAME_INDEX, EnvironmentInformers::indexPipelinePod))
                    .runnableInformer(0L)
                    .itemStore(trimmingItemStore(EnvironmentInformers::trimPodForCache));
        }

        EnvironmentInformers bundle = new EnvironmentInformers(
                environmentName, fingerprint, client, appPods, appStatefulSets, jobs, buildPods, dispatchExecutor, hooks);
        bundle.wireAndStart();
        return bundle;
    }

    void wireAndStart() {
        wireApplicationPods();
        wireApplicationStatefulSets();
        wirePipelineJobs();
        wirePipelinePods();
    }

    Fingerprint fingerprint() {
        return fingerprint;
    }

    String environmentName() {
        return environmentName;
    }

    boolean isClosed() {
        return closed.get();
    }

    boolean hasStoppedInformer() {
        return !closed.get()
                && (isStopped(applicationPods)
                || isStopped(applicationStatefulSets)
                || isStopped(pipelineJobs)
                || isStopped(pipelinePods));
    }

    boolean hasActiveSubscribers() {
        return !appPodSubscribers.isEmpty() || !pipelinePodSubscribers.isEmpty();
    }

    Optional<List<Pod>> listApplicationPods(String namespace, String applicationName) {
        if (!isLive(applicationPods)) {
            return Optional.empty();
        }
        return Optional.of(readApplicationPods(namespace, applicationName));
    }

    Optional<StatefulSet> findApplicationStatefulSet(String namespace, String applicationName) {
        if (!isLive(applicationStatefulSets)) {
            return Optional.empty();
        }
        StatefulSet statefulSet = applicationStatefulSets.getStore()
                .getByKey(Cache.namespaceKeyFunc(namespace, applicationName));
        return Optional.ofNullable(statefulSet);
    }

    boolean isApplicationStatefulSetLive() {
        return isLive(applicationStatefulSets);
    }

    Optional<Job> findPipelineJobByName(String jobName) {
        if (!isLive(pipelineJobs) || StringUtils.isBlank(fingerprint.workNamespace())) {
            return Optional.empty();
        }
        Job job = pipelineJobs.getStore().getByKey(Cache.namespaceKeyFunc(fingerprint.workNamespace(), jobName));
        return Optional.ofNullable(job);
    }

    Optional<Job> findPipelineJobByPipelineId(String pipelineId) {
        if (!isLive(pipelineJobs) || StringUtils.isBlank(pipelineId)) {
            return Optional.empty();
        }
        List<Job> jobs = pipelineJobs.getIndexer().byIndex(PIPELINE_ID_INDEX, pipelineId);
        if (jobs == null || jobs.isEmpty()) {
            return Optional.empty();
        }
        return Optional.of(jobs.getFirst());
    }

    boolean isPipelineJobLive() {
        return isLive(pipelineJobs);
    }

    Optional<List<Pod>> listPipelinePodsByJobName(String jobName) {
        if (!isLive(pipelinePods) || StringUtils.isBlank(jobName)) {
            return Optional.empty();
        }
        List<Pod> pods = pipelinePods.getIndexer().byIndex(JOB_NAME_INDEX, jobName);
        return Optional.of(pods == null ? List.of() : List.copyOf(pods));
    }

    Optional<AutoCloseable> subscribeApplicationPods(
            String namespace,
            String applicationName,
            Consumer<List<Pod>> onSnapshot,
            Runnable onUnavailable
    ) {
        if (!isLive(applicationPods)) {
            return Optional.empty();
        }
        String key = appKey(namespace, applicationName);
        AppPodSubscriber subscriber = new AppPodSubscriber(key, onSnapshot, onUnavailable);
        Set<AppPodSubscriber> subscribers = appPodSubscribers.computeIfAbsent(key, _ -> new CopyOnWriteArraySet<>());
        subscribers.add(subscriber);

        if (closed.get() || !isLive(applicationPods)) {
            removeAppPodSubscriber(key, subscriber);
            return Optional.empty();
        }

        subscriber.deliverCurrent(() -> readApplicationPods(namespace, applicationName));
        return Optional.of(() -> {
            subscriber.close();
            removeAppPodSubscriber(key, subscriber);
        });
    }

    Optional<AutoCloseable> subscribePipelinePods(
            String jobName,
            Consumer<Pod> onPodUpdated,
            Runnable onPodDeleted,
            Runnable onUnavailable
    ) {
        if (!isLive(pipelinePods) || StringUtils.isBlank(jobName)) {
            return Optional.empty();
        }
        PipelinePodSubscriber subscriber = new PipelinePodSubscriber(jobName, onPodUpdated, onPodDeleted, onUnavailable);
        Set<PipelinePodSubscriber> subscribers = pipelinePodSubscribers.computeIfAbsent(jobName, _ -> new CopyOnWriteArraySet<>());
        subscribers.add(subscriber);

        if (closed.get() || !isLive(pipelinePods)) {
            removePipelinePodSubscriber(jobName, subscriber);
            return Optional.empty();
        }

        subscriber.deliverCurrentUpdate(() -> newestPod(readPipelinePods(jobName)), null);
        return Optional.of(() -> {
            subscriber.close();
            removePipelinePodSubscriber(jobName, subscriber);
        });
    }

    @Override
    public void close() {
        if (!closed.compareAndSet(false, true)) {
            return;
        }
        notifyAllAppPodSubscribersUnavailable();
        notifyAllPipelinePodSubscribersUnavailable();
        stopQuietly(applicationPods);
        stopQuietly(applicationStatefulSets);
        stopQuietly(pipelineJobs);
        stopQuietly(pipelinePods);
        closeQuietly(client);
    }

    private void wireApplicationPods() {
        if (applicationPods == null) {
            return;
        }
        applicationPods.exceptionHandler(exceptionHandler("application-pods"));
        applicationPods.addEventHandler(new ResourceEventHandler<>() {
            @Override
            public void onAdd(Pod pod) {
                notifyAppPodChange(pod);
                if (applicationPods.hasSynced() && hasFatalWaitingReason(pod)) {
                    emitWorkloadEvent(pod);
                }
            }

            @Override
            public void onUpdate(Pod oldPod, Pod newPod) {
                notifyAppPodChange(newPod);
                if (!hasFatalWaitingReason(oldPod) && hasFatalWaitingReason(newPod)) {
                    emitWorkloadEvent(newPod);
                }
            }

            @Override
            public void onDelete(Pod pod, boolean deletedFinalStateUnknown) {
                notifyAppPodChange(pod);
            }
        });
        var stopped = applicationPods.stopped();
        if (stopped != null) {
            stopped.whenComplete((_, _) -> notifyAllAppPodSubscribersUnavailable());
        }
        applicationPods.start();
    }

    private void wireApplicationStatefulSets() {
        if (applicationStatefulSets == null) {
            return;
        }
        applicationStatefulSets.exceptionHandler(exceptionHandler("application-statefulsets"));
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
            }

            @Override
            public void onDelete(StatefulSet statefulSet, boolean deletedFinalStateUnknown) {
                emitWorkloadEvent(statefulSet);
            }
        });
        applicationStatefulSets.start();
    }

    private void wirePipelineJobs() {
        if (pipelineJobs == null) {
            return;
        }
        pipelineJobs.exceptionHandler(exceptionHandler("pipeline-jobs"));
        pipelineJobs.addEventHandler(new ResourceEventHandler<>() {
            @Override
            public void onAdd(Job job) {
                if (pipelineJobs.hasSynced() && isJobTerminal(job)) {
                    emitBuildJobEvent(job);
                }
            }

            @Override
            public void onUpdate(Job oldJob, Job newJob) {
                if (!isJobTerminal(oldJob) && isJobTerminal(newJob)) {
                    emitBuildJobEvent(newJob);
                }
            }

            @Override
            public void onDelete(Job job, boolean deletedFinalStateUnknown) {
                if (!isJobTerminal(job)) {
                    emitBuildJobEvent(job);
                }
            }
        });
        pipelineJobs.start();
    }

    private void wirePipelinePods() {
        if (pipelinePods == null) {
            return;
        }
        pipelinePods.exceptionHandler(exceptionHandler("pipeline-pods"));
        pipelinePods.addEventHandler(new ResourceEventHandler<>() {
            @Override
            public void onAdd(Pod pod) {
                notifyPipelinePodUpdated(pod);
            }

            @Override
            public void onUpdate(Pod oldPod, Pod newPod) {
                notifyPipelinePodUpdated(newPod);
            }

            @Override
            public void onDelete(Pod pod, boolean deletedFinalStateUnknown) {
                notifyPipelinePodDeleted(pod);
            }
        });
        var stopped = pipelinePods.stopped();
        if (stopped != null) {
            stopped.whenComplete((_, _) -> notifyAllPipelinePodSubscribersUnavailable());
        }
        pipelinePods.start();
    }

    private void notifyAppPodChange(Pod pod) {
        if (pod == null || pod.getMetadata() == null) {
            return;
        }
        String namespace = pod.getMetadata().getNamespace();
        String appName = label(pod, APPLICATION_NAME_LABEL);
        if (StringUtils.isAnyBlank(namespace, appName)) {
            return;
        }
        String key = appKey(namespace, appName);
        Set<AppPodSubscriber> subscribers = appPodSubscribers.get(key);
        if (subscribers == null || subscribers.isEmpty()) {
            return;
        }
        dispatch(() -> {
            if (closed.get()) {
                return;
            }
            for (AppPodSubscriber subscriber : subscribers) {
                subscriber.deliverCurrent(() -> readApplicationPods(namespace, appName));
            }
        });
    }

    private void notifyPipelinePodUpdated(Pod pod) {
        String jobName = label(pod, JOB_NAME_LABEL);
        if (StringUtils.isBlank(jobName)) {
            return;
        }
        Set<PipelinePodSubscriber> subscribers = pipelinePodSubscribers.get(jobName);
        if (subscribers == null || subscribers.isEmpty()) {
            return;
        }
        dispatch(() -> {
            if (closed.get()) {
                return;
            }
            for (PipelinePodSubscriber subscriber : subscribers) {
                subscriber.deliverCurrentUpdate(() -> newestPod(readPipelinePods(jobName)), pod);
            }
        });
    }

    private void notifyPipelinePodDeleted(Pod pod) {
        String jobName = label(pod, JOB_NAME_LABEL);
        if (StringUtils.isBlank(jobName)) {
            return;
        }
        Set<PipelinePodSubscriber> subscribers = pipelinePodSubscribers.get(jobName);
        if (subscribers == null || subscribers.isEmpty()) {
            return;
        }
        dispatch(() -> {
            if (closed.get()) {
                return;
            }
            for (PipelinePodSubscriber subscriber : subscribers) {
                subscriber.deliverCurrentAfterDelete(() -> newestPod(readPipelinePods(jobName)));
            }
        });
    }

    private void emitBuildJobEvent(Job job) {
        if (closed.get() || hooks == null) {
            return;
        }
        String pipelineId = label(job, PipelineBuildPod.PIPELINE_ID_LABEL);
        if (StringUtils.isBlank(pipelineId)) {
            return;
        }
        PipelineBuildJobEvent event = new PipelineBuildJobEvent(environmentName, pipelineId);
        dispatch(() -> {
            if (!closed.get()) {
                hooks.onBuildJobEvent(event);
            }
        });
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
        dispatch(() -> {
            if (!closed.get()) {
                hooks.onApplicationWorkloadEvent(event);
            }
        });
    }

    private void emitWorkloadEvent(Pod pod) {
        if (closed.get() || hooks == null || pod == null || pod.getMetadata() == null) {
            return;
        }
        String namespace = pod.getMetadata().getNamespace();
        String appName = label(pod, APPLICATION_NAME_LABEL);
        if (StringUtils.isAnyBlank(namespace, appName)) {
            return;
        }
        ApplicationWorkloadEvent event = new ApplicationWorkloadEvent(environmentName, namespace, appName);
        dispatch(() -> {
            if (!closed.get()) {
                hooks.onApplicationWorkloadEvent(event);
            }
        });
    }

    private void dispatch(Runnable task) {
        try {
            dispatchExecutor.execute(task);
        } catch (RejectedExecutionException _) {
            // Informer manager is shutting down.
        }
    }

    private List<Pod> readApplicationPods(String namespace, String applicationName) {
        List<Pod> pods = applicationPods.getIndexer().byIndex(APP_KEY_INDEX, appKey(namespace, applicationName));
        return pods == null ? List.of() : List.copyOf(pods);
    }

    private List<Pod> readPipelinePods(String jobName) {
        List<Pod> pods = pipelinePods.getIndexer().byIndex(JOB_NAME_INDEX, jobName);
        return pods == null ? List.of() : List.copyOf(pods);
    }

    private void removeAppPodSubscriber(String key, AppPodSubscriber subscriber) {
        appPodSubscribers.computeIfPresent(key, (_, set) -> {
            set.remove(subscriber);
            return set.isEmpty() ? null : set;
        });
    }

    private void removePipelinePodSubscriber(String key, PipelinePodSubscriber subscriber) {
        pipelinePodSubscribers.computeIfPresent(key, (_, set) -> {
            set.remove(subscriber);
            return set.isEmpty() ? null : set;
        });
    }

    private void notifyAllAppPodSubscribersUnavailable() {
        List<AppPodSubscriber> snapshot = appPodSubscribers.values().stream()
                .flatMap(Set::stream)
                .toList();
        appPodSubscribers.clear();
        if (snapshot.isEmpty()) {
            return;
        }
        dispatch(() -> snapshot.forEach(AppPodSubscriber::unavailable));
    }

    private void notifyAllPipelinePodSubscribersUnavailable() {
        List<PipelinePodSubscriber> snapshot = pipelinePodSubscribers.values().stream()
                .flatMap(Set::stream)
                .toList();
        pipelinePodSubscribers.clear();
        if (snapshot.isEmpty()) {
            return;
        }
        dispatch(() -> snapshot.forEach(PipelinePodSubscriber::unavailable));
    }

    private ExceptionHandler exceptionHandler(String resourceLabel) {
        return (isStarted, throwable) -> {
            if (isFatalAuthOrPermissionError(throwable)) {
                log.warn("Stopping {} informer for environment {} due to Kubernetes auth/permission error; "
                        + "falling back to direct API calls: {}", resourceLabel, environmentName, throwable.getMessage());
                return false;
            }
            log.debug("{} informer for environment {} hit error (started={}), will retry: {}",
                    resourceLabel, environmentName, isStarted, throwable.getMessage());
            return !closed.get();
        };
    }

    private static boolean isFatalAuthOrPermissionError(Throwable throwable) {
        Throwable cursor = throwable;
        while (cursor != null) {
            if (cursor instanceof KubernetesClientException kce) {
                int code = kce.getCode();
                if (code == 401 || code == 403) {
                    return true;
                }
            }
            cursor = cursor.getCause();
        }
        return false;
    }

    private boolean isLive(SharedIndexInformer<?> informer) {
        return !closed.get()
                && informer != null
                && informer.isRunning()
                && informer.hasSynced()
                && informer.isWatching();
    }

    private static boolean isStopped(SharedIndexInformer<?> informer) {
        return informer != null && !informer.isRunning();
    }

    private static <T extends HasMetadata> ItemStore<T> trimmingItemStore(UnaryOperator<T> trimmer) {
        return new BasicItemStore<>(Cache::metaNamespaceKeyFunc) {
            @Override
            public T put(String key, T item) {
                return super.put(key, item == null ? null : trimmer.apply(item));
            }
        };
    }

    static Pod trimPodForCache(Pod pod) {
        if (pod == null) {
            return null;
        }
        trimMetadata(pod.getMetadata());
        if (pod.getSpec() != null) {
            PodSpec minimalSpec = new PodSpec();
            minimalSpec.setNodeName(pod.getSpec().getNodeName());
            pod.setSpec(minimalSpec);
        }
        return pod;
    }

    static StatefulSet trimStatefulSetForCache(StatefulSet statefulSet) {
        if (statefulSet == null) {
            return null;
        }
        trimMetadata(statefulSet.getMetadata());
        StatefulSetSpec spec = statefulSet.getSpec();
        if (spec != null) {
            StatefulSetSpec minimalSpec = new StatefulSetSpec();
            minimalSpec.setReplicas(spec.getReplicas());
            if (spec.getTemplate() != null && spec.getTemplate().getSpec() != null) {
                PodSpec minimalPodSpec = new PodSpec();
                List<Container> containers = spec.getTemplate().getSpec().getContainers();
                if (containers != null) {
                    minimalPodSpec.setContainers(containers.stream()
                            .filter(Objects::nonNull)
                            .map(container -> {
                                Container minimal = new Container();
                                minimal.setName(container.getName());
                                minimal.setImage(container.getImage());
                                return minimal;
                            })
                            .toList());
                }
                PodTemplateSpec minimalTemplate = new PodTemplateSpec();
                minimalTemplate.setSpec(minimalPodSpec);
                minimalSpec.setTemplate(minimalTemplate);
            }
            statefulSet.setSpec(minimalSpec);
        }
        return statefulSet;
    }

    static Job trimJobForCache(Job job) {
        if (job == null) {
            return null;
        }
        trimMetadata(job.getMetadata());
        JobSpec spec = job.getSpec();
        if (spec != null && spec.getTemplate() != null && spec.getTemplate().getSpec() != null) {
            PodSpec originalPodSpec = spec.getTemplate().getSpec();
            PodSpec minimalPodSpec = new PodSpec();
            if (originalPodSpec.getInitContainers() != null) {
                minimalPodSpec.setInitContainers(originalPodSpec.getInitContainers().stream()
                        .filter(Objects::nonNull)
                        .map(EnvironmentInformers::nameOnlyContainer)
                        .toList());
            }
            if (originalPodSpec.getContainers() != null) {
                minimalPodSpec.setContainers(originalPodSpec.getContainers().stream()
                        .filter(Objects::nonNull)
                        .map(EnvironmentInformers::nameOnlyContainer)
                        .toList());
            }
            PodTemplateSpec minimalTemplate = new PodTemplateSpec();
            minimalTemplate.setSpec(minimalPodSpec);
            JobSpec minimalJobSpec = new JobSpec();
            minimalJobSpec.setTemplate(minimalTemplate);
            job.setSpec(minimalJobSpec);
        }
        return job;
    }

    private static Container nameOnlyContainer(Container container) {
        Container minimal = new Container();
        minimal.setName(container.getName());
        return minimal;
    }

    private static void trimMetadata(ObjectMeta metadata) {
        if (metadata == null) {
            return;
        }
        metadata.setManagedFields(null);
        Map<String, String> annotations = metadata.getAnnotations();
        if (annotations != null && annotations.containsKey(LAST_APPLIED_CONFIG_ANNOTATION)) {
            Map<String, String> filtered = new LinkedHashMap<>(annotations);
            filtered.remove(LAST_APPLIED_CONFIG_ANNOTATION);
            metadata.setAnnotations(filtered);
        }
    }

    static List<String> indexApplicationPod(Pod pod) {
        if (pod == null || pod.getMetadata() == null) {
            return List.of();
        }
        String namespace = pod.getMetadata().getNamespace();
        String appName = label(pod, APPLICATION_NAME_LABEL);
        if (StringUtils.isAnyBlank(namespace, appName)) {
            return List.of();
        }
        return List.of(appKey(namespace, appName));
    }

    static List<String> indexPipelineJob(Job job) {
        String pipelineId = label(job, PipelineBuildPod.PIPELINE_ID_LABEL);
        return StringUtils.isBlank(pipelineId) ? List.of() : List.of(pipelineId);
    }

    static List<String> indexPipelinePod(Pod pod) {
        String jobName = label(pod, JOB_NAME_LABEL);
        return StringUtils.isBlank(jobName) ? List.of() : List.of(jobName);
    }

    static String appKey(String namespace, String applicationName) {
        return namespace + "/" + applicationName;
    }

    static boolean isJobTerminal(Job job) {
        PipelineJobStatus status = KubernetesPipelineJobGateway.toJobStatus(job);
        return status == PipelineJobStatus.SUCCEEDED || status == PipelineJobStatus.FAILED;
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

    static Pod newestPod(List<Pod> pods) {
        if (pods == null || pods.isEmpty()) {
            return null;
        }
        return pods.stream()
                .filter(Objects::nonNull)
                .max(Comparator.comparing(pod -> pod.getMetadata() != null
                        ? StringUtils.defaultString(pod.getMetadata().getCreationTimestamp())
                        : ""))
                .orElse(null);
    }

    private static String pipelineAnnotation(StatefulSet statefulSet) {
        if (statefulSet == null || statefulSet.getMetadata() == null || statefulSet.getMetadata().getAnnotations() == null) {
            return null;
        }
        return statefulSet.getMetadata().getAnnotations().get(StatefulSetProcessor.PIPELINE_ID_ANNOTATION);
    }

    private static String label(HasMetadata resource, String key) {
        if (resource == null || resource.getMetadata() == null || resource.getMetadata().getLabels() == null) {
            return null;
        }
        return resource.getMetadata().getLabels().get(key);
    }

    private static void stopQuietly(SharedIndexInformer<?> informer) {
        if (informer == null) {
            return;
        }
        try {
            informer.stop();
        } catch (Exception _) {
        }
    }

    private static void closeQuietly(AutoCloseable resource) {
        if (resource == null) {
            return;
        }
        try {
            resource.close();
        } catch (Exception _) {
        }
    }

    private static final class AppPodSubscriber {
        private final String key;
        private final Consumer<List<Pod>> onSnapshot;
        private final Runnable onUnavailable;
        private final AtomicBoolean closed = new AtomicBoolean(false);

        AppPodSubscriber(String key, Consumer<List<Pod>> onSnapshot, Runnable onUnavailable) {
            this.key = key;
            this.onSnapshot = onSnapshot;
            this.onUnavailable = onUnavailable;
        }

        synchronized void deliverCurrent(Supplier<List<Pod>> snapshotSupplier) {
            if (closed.get()) {
                return;
            }
            try {
                onSnapshot.accept(snapshotSupplier.get());
            } catch (Exception exception) {
                log.debug("Application pod subscriber {} failed: {}", key, exception.getMessage());
            }
        }

        synchronized void unavailable() {
            if (closed.compareAndSet(false, true)) {
                try {
                    onUnavailable.run();
                } catch (Exception exception) {
                    log.debug("Application pod subscriber {} unavailable callback failed: {}", key, exception.getMessage());
                }
            }
        }

        void close() {
            closed.set(true);
        }
    }

    private static final class PipelinePodSubscriber {
        private final String jobName;
        private final Consumer<Pod> onPodUpdated;
        private final Runnable onPodDeleted;
        private final Runnable onUnavailable;
        private final AtomicBoolean closed = new AtomicBoolean(false);

        PipelinePodSubscriber(String jobName, Consumer<Pod> onPodUpdated, Runnable onPodDeleted, Runnable onUnavailable) {
            this.jobName = jobName;
            this.onPodUpdated = onPodUpdated;
            this.onPodDeleted = onPodDeleted;
            this.onUnavailable = onUnavailable;
        }

        synchronized void deliverCurrentUpdate(Supplier<Pod> latestPodSupplier, Pod fallbackIfNull) {
            if (closed.get()) {
                return;
            }
            try {
                Pod latest = latestPodSupplier.get();
                onPodUpdated.accept(latest != null ? latest : fallbackIfNull);
            } catch (Exception exception) {
                log.debug("Pipeline pod subscriber {} failed: {}", jobName, exception.getMessage());
            }
        }

        synchronized void deliverCurrentAfterDelete(Supplier<Pod> remainingPodSupplier) {
            if (closed.get()) {
                return;
            }
            try {
                Pod remaining = remainingPodSupplier.get();
                if (remaining != null) {
                    onPodUpdated.accept(remaining);
                } else {
                    onPodDeleted.run();
                }
            } catch (Exception exception) {
                log.debug("Pipeline pod subscriber {} delete callback failed: {}", jobName, exception.getMessage());
            }
        }

        synchronized void unavailable() {
            if (closed.compareAndSet(false, true)) {
                try {
                    onUnavailable.run();
                } catch (Exception exception) {
                    log.debug("Pipeline pod subscriber {} unavailable callback failed: {}", jobName, exception.getMessage());
                }
            }
        }

        void close() {
            closed.set(true);
        }
    }
}
