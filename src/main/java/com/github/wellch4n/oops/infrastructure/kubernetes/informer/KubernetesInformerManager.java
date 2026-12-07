package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.application.event.EnvironmentConfigChangedEvent;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesClients;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.client.KubernetesClient;
import jakarta.annotation.PreDestroy;
import java.util.HashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executor;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.Consumer;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationEventPublisher;
import org.springframework.context.event.EventListener;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/**
 * Manages per-environment {@link io.fabric8.kubernetes.client.informers.SharedIndexInformer} bundles on this
 * OOPS server.
 *
 * <p>Each OOPS instance in a multi-server deployment runs its own informer bundles (because HTTP/SSE traffic and
 * pipeline work can land on any node). Every bundle owns a dedicated long-lived {@link KubernetesClient} separate
 * from {@code KubernetesClientPool} (whose 10-minute idle eviction would kill active informers).
 *
 * <p>Cross-node configuration changes (cluster URL, token, workNamespace, or environment deletion performed on
 * another server) are reconciled in two ways:
 * <ol>
 *   <li>On every lookup/subscription, the passed {@link Environment}'s connection fingerprint is compared against
 *       the cached bundle; a mismatch atomically swaps in a new bundle and closes the old one.</li>
 *   <li>A 30-second scheduled reconciliation against {@link EnvironmentRepository} starts informers for newly added
 *       environments, swaps updated ones, and shuts down bundles for deleted environments across all nodes.</li>
 * </ol>
 */
@Slf4j
@Component
public class KubernetesInformerManager {

    @FunctionalInterface
    interface BundleFactory {
        EnvironmentInformers create(
                String environmentName,
                EnvironmentInformers.Fingerprint fingerprint,
                Executor dispatchExecutor,
                EnvironmentInformers.LifecycleHooks hooks
        );
    }

    private final EnvironmentRepository environmentRepository;
    private final ApplicationEventPublisher eventPublisher;
    private final BundleFactory bundleFactory;
    private final ExecutorService ownedExecutor;
    private final Executor dispatchExecutor;
    private final ConcurrentHashMap<String, EnvironmentInformers> bundles = new ConcurrentHashMap<>();
    private final AtomicBoolean shuttingDown = new AtomicBoolean(false);
    private final AtomicBoolean reconciling = new AtomicBoolean(false);
    private final EnvironmentInformers.LifecycleHooks lifecycleHooks;

    @Autowired
    public KubernetesInformerManager(EnvironmentRepository environmentRepository,
                                     ApplicationEventPublisher eventPublisher) {
        this(
                environmentRepository,
                eventPublisher,
                KubernetesInformerManager::createDefaultBundle,
                Executors.newVirtualThreadPerTaskExecutor(),
                true
        );
    }

    KubernetesInformerManager(EnvironmentRepository environmentRepository,
                              ApplicationEventPublisher eventPublisher,
                              BundleFactory bundleFactory,
                              Executor dispatchExecutor) {
        this(environmentRepository, eventPublisher, bundleFactory, dispatchExecutor, false);
    }

    private KubernetesInformerManager(EnvironmentRepository environmentRepository,
                                      ApplicationEventPublisher eventPublisher,
                                      BundleFactory bundleFactory,
                                      Executor dispatchExecutor,
                                      boolean ownsExecutor) {
        this.environmentRepository = environmentRepository;
        this.eventPublisher = eventPublisher;
        this.bundleFactory = bundleFactory;
        this.dispatchExecutor = dispatchExecutor;
        this.ownedExecutor = ownsExecutor && dispatchExecutor instanceof ExecutorService es ? es : null;
        this.lifecycleHooks = new EnvironmentInformers.LifecycleHooks() {
            @Override
            public void onBuildJobEvent(PipelineBuildJobEvent event) {
                eventPublisher.publishEvent(event);
            }

            @Override
            public void onApplicationWorkloadEvent(ApplicationWorkloadEvent event) {
                eventPublisher.publishEvent(event);
            }
        };
    }

    private static EnvironmentInformers createDefaultBundle(
            String environmentName,
            EnvironmentInformers.Fingerprint fingerprint,
            Executor dispatchExecutor,
            EnvironmentInformers.LifecycleHooks hooks
    ) {
        Environment.KubernetesApiServer apiServer = Environment.KubernetesApiServer.of(
                fingerprint.apiServerUrl(), fingerprint.token());
        KubernetesClient client = KubernetesClients.from(apiServer);
        try {
            return EnvironmentInformers.startDefault(environmentName, fingerprint, client, dispatchExecutor, hooks);
        } catch (Exception exception) {
            try {
                client.close();
            } catch (Exception _) {
            }
            throw exception;
        }
    }

    @EventListener(ApplicationReadyEvent.class)
    public void onApplicationReady() {
        dispatchExecutor.execute(this::reconcileEnvironments);
    }

    @EventListener
    public void onEnvironmentConfigChanged(EnvironmentConfigChangedEvent event) {
        dispatchExecutor.execute(this::reconcileEnvironments);
    }

    @Scheduled(fixedDelay = 30_000)
    public void reconcileEnvironments() {
        if (shuttingDown.get() || !reconciling.compareAndSet(false, true)) {
            return;
        }
        try {
            List<Environment> environments = environmentRepository.findAll();
            Set<String> activeNames = new HashSet<>();
            for (Environment environment : environments) {
                if (environment == null || StringUtils.isBlank(environment.getName())) {
                    continue;
                }
                activeNames.add(environment.getName());
                ensureBundle(environment);
            }
            for (String existingName : List.copyOf(bundles.keySet())) {
                if (!activeNames.contains(existingName)) {
                    EnvironmentInformers removed = bundles.remove(existingName);
                    closeQuietly(removed);
                }
            }
        } catch (Exception exception) {
            log.warn("Failed to reconcile environment informers: {}", exception.getMessage());
        } finally {
            reconciling.set(false);
        }
    }

    public Optional<List<Pod>> listApplicationPods(Environment environment, String namespace, String applicationName) {
        if (StringUtils.isAnyBlank(namespace, applicationName)) {
            return Optional.empty();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null) {
            return Optional.empty();
        }
        return bundle.listApplicationPods(namespace, applicationName);
    }

    public CacheLookup<StatefulSet> findApplicationStatefulSet(
            Environment environment,
            String namespace,
            String applicationName
    ) {
        if (StringUtils.isAnyBlank(namespace, applicationName)) {
            return CacheLookup.unavailable();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null || !bundle.isApplicationStatefulSetLive()) {
            return CacheLookup.unavailable();
        }
        return bundle.findApplicationStatefulSet(namespace, applicationName)
                .map(CacheLookup::hit)
                .orElseGet(CacheLookup::absent);
    }

    public CacheLookup<Job> findPipelineJobByName(Environment environment, String jobName) {
        if (StringUtils.isBlank(jobName)) {
            return CacheLookup.unavailable();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null || !bundle.isPipelineJobLive()) {
            return CacheLookup.unavailable();
        }
        return bundle.findPipelineJobByName(jobName)
                .map(CacheLookup::hit)
                .orElseGet(CacheLookup::absent);
    }

    public CacheLookup<Job> findPipelineJobByPipelineId(Environment environment, String pipelineId) {
        if (StringUtils.isBlank(pipelineId)) {
            return CacheLookup.unavailable();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null || !bundle.isPipelineJobLive()) {
            return CacheLookup.unavailable();
        }
        return bundle.findPipelineJobByPipelineId(pipelineId)
                .map(CacheLookup::hit)
                .orElseGet(CacheLookup::absent);
    }

    public Optional<List<Pod>> listPipelinePodsByJobName(Environment environment, String jobName) {
        if (StringUtils.isBlank(jobName)) {
            return Optional.empty();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null) {
            return Optional.empty();
        }
        return bundle.listPipelinePodsByJobName(jobName);
    }

    public Optional<AutoCloseable> subscribeApplicationPods(
            Environment environment,
            String namespace,
            String applicationName,
            Consumer<List<Pod>> onSnapshot,
            Runnable onUnavailable
    ) {
        if (StringUtils.isAnyBlank(namespace, applicationName)) {
            return Optional.empty();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null) {
            return Optional.empty();
        }
        return bundle.subscribeApplicationPods(namespace, applicationName, onSnapshot, onUnavailable);
    }

    public Optional<AutoCloseable> subscribePipelinePods(
            Environment environment,
            String jobName,
            Consumer<Pod> onPodUpdated,
            Runnable onPodDeleted,
            Runnable onUnavailable
    ) {
        if (StringUtils.isBlank(jobName)) {
            return Optional.empty();
        }
        EnvironmentInformers bundle = ensureBundle(environment);
        if (bundle == null) {
            return Optional.empty();
        }
        return bundle.subscribePipelinePods(jobName, onPodUpdated, onPodDeleted, onUnavailable);
    }

    EnvironmentInformers ensureBundle(Environment environment) {
        if (shuttingDown.get() || environment == null || StringUtils.isBlank(environment.getName())) {
            return null;
        }
        String name = environment.getName();
        EnvironmentInformers.Fingerprint fingerprint = EnvironmentInformers.Fingerprint.of(environment);
        if (fingerprint == null) {
            EnvironmentInformers removed = bundles.remove(name);
            closeQuietly(removed);
            return null;
        }

        EnvironmentInformers existing = bundles.get(name);
        if (existing != null && !existing.isClosed() && existing.fingerprint().equals(fingerprint)) {
            return existing;
        }

        AtomicReference<EnvironmentInformers> replaced = new AtomicReference<>();
        EnvironmentInformers active = bundles.compute(name, (_, current) -> {
            if (shuttingDown.get()) {
                return null;
            }
            if (current != null && !current.isClosed() && current.fingerprint().equals(fingerprint)) {
                return current;
            }
            if (current != null) {
                replaced.set(current);
            }
            try {
                return bundleFactory.create(name, fingerprint, dispatchExecutor, lifecycleHooks);
            } catch (Exception exception) {
                log.warn("Failed to start Kubernetes informers for environment {}: {}", name, exception.getMessage());
                return null;
            }
        });
        closeQuietly(replaced.get());
        return active;
    }

    int activeBundleCount() {
        return bundles.size();
    }

    @PreDestroy
    public void shutdown() {
        if (!shuttingDown.compareAndSet(false, true)) {
            return;
        }
        List<EnvironmentInformers> toClose = List.copyOf(bundles.values());
        bundles.clear();
        toClose.forEach(KubernetesInformerManager::closeQuietly);
        if (ownedExecutor != null) {
            ownedExecutor.close();
        }
    }

    private static void closeQuietly(EnvironmentInformers bundle) {
        if (bundle == null) {
            return;
        }
        try {
            bundle.close();
        } catch (Exception exception) {
            log.debug("Failed to close informer bundle for {}: {}", bundle.environmentName(), exception.getMessage());
        }
    }
}
