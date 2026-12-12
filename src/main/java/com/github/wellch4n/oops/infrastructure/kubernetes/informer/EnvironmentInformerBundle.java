package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationWorkloadEvent;
import com.github.wellch4n.oops.application.event.PipelineBuildJobEvent;
import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.Executor;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import org.apache.commons.lang3.StringUtils;

/**
 * Coordinates the long-lived informer bundle ({@link ApplicationInformers} + {@link PipelineInformers}) and shared
 * {@link KubernetesClient} lifecycle for a single {@link Environment} on this server.
 *
 * <p>Every handler and subscriber callback runs off the Fabric8 informer dispatcher thread on the provided
 * {@link Executor} so slow receivers or DB work can never stall informer processing.
 */
final class EnvironmentInformerBundle implements AutoCloseable {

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

        void onApplicationRuntimeSpecChanged(ApplicationRuntimeSpecChangedEvent event);

        void onApplicationExpertConfigChanged(ApplicationExpertConfigChangedEvent event);
    }

    private final String environmentName;
    private final Fingerprint fingerprint;
    private final KubernetesClient client;
    private final AtomicBoolean closed;
    private final ApplicationInformers applicationInformers;
    private final PipelineInformers pipelineInformers;

    private EnvironmentInformerBundle(
            String environmentName,
            Fingerprint fingerprint,
            KubernetesClient client,
            AtomicBoolean closed,
            ApplicationInformers applicationInformers,
            PipelineInformers pipelineInformers
    ) {
        this.environmentName = environmentName;
        this.fingerprint = fingerprint;
        this.client = client;
        this.closed = closed;
        this.applicationInformers = applicationInformers;
        this.pipelineInformers = pipelineInformers;
    }

    EnvironmentInformerBundle(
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
        this.closed = new AtomicBoolean(false);
        this.applicationInformers = new ApplicationInformers(
                environmentName, applicationPods, applicationStatefulSets, dispatchExecutor, hooks, closed);
        this.pipelineInformers = new PipelineInformers(
                environmentName,
                fingerprint != null ? fingerprint.workNamespace() : null,
                pipelineJobs,
                pipelinePods,
                dispatchExecutor,
                hooks,
                closed);
    }

    static EnvironmentInformerBundle startDefault(
            String environmentName,
            Fingerprint fingerprint,
            KubernetesClient client,
            Executor dispatchExecutor,
            LifecycleHooks hooks
    ) {
        AtomicBoolean closed = new AtomicBoolean(false);
        ApplicationInformers appInformers = ApplicationInformers.create(
                environmentName, client, dispatchExecutor, hooks, closed);
        PipelineInformers pipelineInformers = PipelineInformers.create(
                environmentName,
                fingerprint != null ? fingerprint.workNamespace() : null,
                client,
                dispatchExecutor,
                hooks,
                closed);

        EnvironmentInformerBundle bundle = new EnvironmentInformerBundle(
                environmentName, fingerprint, client, closed, appInformers, pipelineInformers);
        bundle.wireAndStart();
        return bundle;
    }

    void wireAndStart() {
        applicationInformers.wireAndStart();
        pipelineInformers.wireAndStart();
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
                && (applicationInformers.hasStoppedInformer() || pipelineInformers.hasStoppedInformer());
    }

    boolean hasActiveSubscribers() {
        return applicationInformers.hasActiveSubscribers() || pipelineInformers.hasActiveSubscribers();
    }

    Optional<List<Pod>> listApplicationPods(String namespace, String applicationName) {
        return applicationInformers.listPods(namespace, applicationName);
    }

    Optional<StatefulSet> findApplicationStatefulSet(String namespace, String applicationName) {
        return applicationInformers.findStatefulSet(namespace, applicationName);
    }

    boolean isApplicationStatefulSetLive() {
        return applicationInformers.isStatefulSetLive();
    }

    Optional<Job> findPipelineJobByName(String jobName) {
        return pipelineInformers.findJobByName(jobName);
    }

    Optional<Job> findPipelineJobByPipelineId(String pipelineId) {
        return pipelineInformers.findJobByPipelineId(pipelineId);
    }

    boolean isPipelineJobLive() {
        return pipelineInformers.isJobLive();
    }

    Optional<List<Pod>> listPipelinePodsByJobName(String jobName) {
        return pipelineInformers.listPodsByJobName(jobName);
    }

    Optional<AutoCloseable> subscribeApplicationPods(
            String namespace,
            String applicationName,
            Consumer<List<Pod>> onSnapshot,
            Runnable onUnavailable
    ) {
        return applicationInformers.subscribePods(namespace, applicationName, onSnapshot, onUnavailable);
    }

    Optional<AutoCloseable> subscribePipelinePods(
            String jobName,
            Consumer<Pod> onPodUpdated,
            Runnable onPodDeleted,
            Runnable onUnavailable
    ) {
        return pipelineInformers.subscribePods(jobName, onPodUpdated, onPodDeleted, onUnavailable);
    }

    @Override
    public void close() {
        if (!closed.compareAndSet(false, true)) {
            return;
        }
        applicationInformers.close();
        pipelineInformers.close();
        InformerSupport.closeQuietly(client);
    }
}
