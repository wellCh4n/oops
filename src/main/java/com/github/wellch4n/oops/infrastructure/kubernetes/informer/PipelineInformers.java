package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.application.event.PipelineBuildJobEvent;
import com.github.wellch4n.oops.application.port.PipelineJobStatus;
import com.github.wellch4n.oops.domain.shared.OopsTypes;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesPipelineJobGateway;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.informers.ResourceEventHandler;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import io.fabric8.kubernetes.client.informers.cache.Cache;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.concurrent.Executor;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import java.util.function.Supplier;
import org.apache.commons.lang3.StringUtils;

/**
 * Owns the pipeline-domain informers for a single environment:
 * <ul>
 *   <li>Pipeline build Jobs ({@code oops.type=PIPELINE}, scoped to {@code workNamespace}, indexed by {@code oops.pipeline.id})</li>
 *   <li>Pipeline build Pods ({@code oops.type=PIPELINE}, scoped to {@code workNamespace}, indexed by {@code job-name})</li>
 * </ul>
 */
final class PipelineInformers {

    private final String environmentName;
    private final String workNamespace;
    private final SharedIndexInformer<Job> pipelineJobs;
    private final SharedIndexInformer<Pod> pipelinePods;
    private final Executor dispatchExecutor;
    private final EnvironmentInformerBundle.LifecycleHooks hooks;
    private final AtomicBoolean closed;
    private final SubscriberRegistry<PipelinePodSubscriber> podSubscribers;

    PipelineInformers(
            String environmentName,
            String workNamespace,
            SharedIndexInformer<Job> pipelineJobs,
            SharedIndexInformer<Pod> pipelinePods,
            Executor dispatchExecutor,
            EnvironmentInformerBundle.LifecycleHooks hooks,
            AtomicBoolean closed
    ) {
        this.environmentName = environmentName;
        this.workNamespace = workNamespace;
        this.pipelineJobs = pipelineJobs;
        this.pipelinePods = pipelinePods;
        this.dispatchExecutor = dispatchExecutor;
        this.hooks = hooks;
        this.closed = closed;
        this.podSubscribers = new SubscriberRegistry<>(dispatchExecutor, closed);
    }

    static PipelineInformers create(
            String environmentName,
            String workNamespace,
            KubernetesClient client,
            Executor dispatchExecutor,
            EnvironmentInformerBundle.LifecycleHooks hooks,
            AtomicBoolean closed
    ) {
        SharedIndexInformer<Job> jobs = null;
        SharedIndexInformer<Pod> buildPods = null;
        if (StringUtils.isNotBlank(workNamespace)) {
            jobs = client.batch().v1().jobs()
                    .inNamespace(workNamespace)
                    .withLabel(InformerSupport.APPLICATION_TYPE_LABEL, OopsTypes.PIPELINE.name())
                    .runnableInformer(0L)
                    .itemStore(InformerSupport.trimmingItemStore(InformerSupport::trimJobForCache))
                    .addIndexers(Map.of(InformerSupport.PIPELINE_ID_INDEX, InformerSupport::indexPipelineJob));

            buildPods = client.pods()
                    .inNamespace(workNamespace)
                    .withLabel(InformerSupport.APPLICATION_TYPE_LABEL, OopsTypes.PIPELINE.name())
                    .runnableInformer(0L)
                    .itemStore(InformerSupport.trimmingItemStore(InformerSupport::trimPodForCache))
                    .addIndexers(Map.of(InformerSupport.JOB_NAME_INDEX, InformerSupport::indexPipelinePod));
        }
        return new PipelineInformers(environmentName, workNamespace, jobs, buildPods, dispatchExecutor, hooks, closed);
    }

    void wireAndStart() {
        wireJobs();
        wirePods();
    }

    boolean hasStoppedInformer() {
        return InformerSupport.isStopped(pipelineJobs) || InformerSupport.isStopped(pipelinePods);
    }

    boolean hasActiveSubscribers() {
        return podSubscribers.hasActiveSubscribers();
    }

    Optional<Job> findJobByName(String jobName) {
        if (!InformerSupport.isLive(pipelineJobs, closed) || StringUtils.isBlank(workNamespace)) {
            return Optional.empty();
        }
        Job job = pipelineJobs.getStore().getByKey(Cache.namespaceKeyFunc(workNamespace, jobName));
        return Optional.ofNullable(job);
    }

    Optional<Job> findJobByPipelineId(String pipelineId) {
        if (!InformerSupport.isLive(pipelineJobs, closed) || StringUtils.isBlank(pipelineId)) {
            return Optional.empty();
        }
        List<Job> jobs = pipelineJobs.getIndexer().byIndex(InformerSupport.PIPELINE_ID_INDEX, pipelineId);
        if (jobs == null || jobs.isEmpty()) {
            return Optional.empty();
        }
        return Optional.of(jobs.getFirst());
    }

    boolean isJobLive() {
        return InformerSupport.isLive(pipelineJobs, closed);
    }

    Optional<List<Pod>> listPodsByJobName(String jobName) {
        if (!InformerSupport.isLive(pipelinePods, closed) || StringUtils.isBlank(jobName)) {
            return Optional.empty();
        }
        List<Pod> pods = pipelinePods.getIndexer().byIndex(InformerSupport.JOB_NAME_INDEX, jobName);
        return Optional.of(pods == null ? List.of() : List.copyOf(pods));
    }

    Optional<AutoCloseable> subscribePods(
            String jobName,
            Consumer<Pod> onPodUpdated,
            Runnable onPodDeleted,
            Runnable onUnavailable
    ) {
        if (StringUtils.isBlank(jobName)) {
            return Optional.empty();
        }
        PipelinePodSubscriber subscriber = new PipelinePodSubscriber(jobName, onPodUpdated, onPodDeleted, onUnavailable);
        return podSubscribers.register(
                jobName,
                subscriber,
                () -> InformerSupport.isLive(pipelinePods, closed),
                registered -> registered.deliverCurrentUpdate(() -> newestPod(readPods(jobName)), null));
    }

    void close() {
        podSubscribers.notifyAllUnavailable();
        InformerSupport.stopQuietly(pipelineJobs);
        InformerSupport.stopQuietly(pipelinePods);
    }

    private void wireJobs() {
        if (pipelineJobs == null) {
            return;
        }
        pipelineJobs.exceptionHandler(InformerSupport.exceptionHandler(environmentName, "pipeline-jobs", closed));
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

    private void wirePods() {
        if (pipelinePods == null) {
            return;
        }
        pipelinePods.exceptionHandler(InformerSupport.exceptionHandler(environmentName, "pipeline-pods", closed));
        pipelinePods.addEventHandler(new ResourceEventHandler<>() {
            @Override
            public void onAdd(Pod pod) {
                notifyPodUpdated(pod);
            }

            @Override
            public void onUpdate(Pod oldPod, Pod newPod) {
                notifyPodUpdated(newPod);
            }

            @Override
            public void onDelete(Pod pod, boolean deletedFinalStateUnknown) {
                notifyPodDeleted(pod);
            }
        });
        var stopped = pipelinePods.stopped();
        if (stopped != null) {
            stopped.whenComplete((_, _) -> podSubscribers.notifyAllUnavailable());
        }
        pipelinePods.start();
    }

    private void notifyPodUpdated(Pod pod) {
        String jobName = InformerSupport.label(pod, InformerSupport.JOB_NAME_LABEL);
        if (StringUtils.isBlank(jobName)) {
            return;
        }
        podSubscribers.dispatchToKey(
                jobName,
                subscriber -> subscriber.deliverCurrentUpdate(() -> newestPod(readPods(jobName)), pod));
    }

    private void notifyPodDeleted(Pod pod) {
        String jobName = InformerSupport.label(pod, InformerSupport.JOB_NAME_LABEL);
        if (StringUtils.isBlank(jobName)) {
            return;
        }
        podSubscribers.dispatchToKey(
                jobName,
                subscriber -> subscriber.deliverCurrentAfterDelete(() -> newestPod(readPods(jobName))));
    }

    private void emitBuildJobEvent(Job job) {
        if (closed.get() || hooks == null) {
            return;
        }
        String pipelineId = InformerSupport.label(job, PipelineBuildPod.PIPELINE_ID_LABEL);
        if (StringUtils.isBlank(pipelineId)) {
            return;
        }
        PipelineBuildJobEvent event = new PipelineBuildJobEvent(environmentName, pipelineId);
        InformerSupport.dispatch(dispatchExecutor, () -> {
            if (!closed.get()) {
                hooks.onBuildJobEvent(event);
            }
        });
    }

    private List<Pod> readPods(String jobName) {
        List<Pod> pods = pipelinePods.getIndexer().byIndex(InformerSupport.JOB_NAME_INDEX, jobName);
        return pods == null ? List.of() : List.copyOf(pods);
    }

    static boolean isJobTerminal(Job job) {
        PipelineJobStatus status = KubernetesPipelineJobGateway.toJobStatus(job);
        return status == PipelineJobStatus.SUCCEEDED || status == PipelineJobStatus.FAILED;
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

    private static final class PipelinePodSubscriber extends SubscriberRegistry.BaseSubscriber {
        private final Consumer<Pod> onPodUpdated;
        private final Runnable onPodDeleted;

        PipelinePodSubscriber(String jobName, Consumer<Pod> onPodUpdated, Runnable onPodDeleted, Runnable onUnavailable) {
            super(jobName, onUnavailable);
            this.onPodUpdated = onPodUpdated;
            this.onPodDeleted = onPodDeleted;
        }

        void deliverCurrentUpdate(Supplier<Pod> latestPodSupplier, Pod fallbackIfNull) {
            deliver("Pipeline pod", () -> {
                Pod latest = latestPodSupplier.get();
                onPodUpdated.accept(latest != null ? latest : fallbackIfNull);
            });
        }

        void deliverCurrentAfterDelete(Supplier<Pod> remainingPodSupplier) {
            deliver("Pipeline pod delete", () -> {
                Pod remaining = remainingPodSupplier.get();
                if (remaining != null) {
                    onPodUpdated.accept(remaining);
                } else {
                    onPodDeleted.run();
                }
            });
        }
    }
}
