package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.event.ApplicationWorkloadEvent;
import com.github.wellch4n.oops.application.event.EnvironmentConfigChangedEvent;
import com.github.wellch4n.oops.application.event.PipelineBuildJobEvent;
import com.github.wellch4n.oops.application.port.repository.EnvironmentRepository;
import com.github.wellch4n.oops.domain.environment.Environment;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesClients;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import jakarta.annotation.PreDestroy;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.HashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executor;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeUnit;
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
 * Manages per-environment {@link SharedIndexInformer} bundles on this OOPS server.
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
 *       environments, swaps updated ones, recycles degraded bundles whose informers stopped (e.g. after RBAC is
 *       granted or a transient 401/403 clears), and shuts down bundles for deleted environments across all nodes.</li>
 * </ol>
 *
 * <p><b>Read-only cache contract:</b> {@link Pod}, {@link StatefulSet}, and {@link Job} instances returned by this
 * manager come directly from the underlying Fabric8 informer store (with unused heavy spec/managedFields stripped on
 * ingest) and must be treated as immutable by callers; mutating them in place would corrupt the shared index and
 * edge-triggered transition checks.
 */
@Slf4j
@Component
public class KubernetesInformerManager {

    static final Duration REBUILD_COOLDOWN = Duration.ofMinutes(1);

    private record CooldownEntry(EnvironmentInformerBundle.Fingerprint fingerprint, Instant retryAfter) {
    }

    @FunctionalInterface
    interface BundleFactory {
        EnvironmentInformerBundle create(
                String environmentName,
                EnvironmentInformerBundle.Fingerprint fingerprint,
                Executor dispatchExecutor,
                EnvironmentInformerBundle.LifecycleHooks hooks
        );
    }

    private final EnvironmentRepository environmentRepository;
    private final ApplicationEventPublisher eventPublisher;
    private final BundleFactory bundleFactory;
    private final ExecutorService ownedExecutor;
    private final Executor dispatchExecutor;
    private final Clock clock;
    private final ConcurrentHashMap<String, EnvironmentInformerBundle> bundles = new ConcurrentHashMap<>();
    private final ConcurrentHashMap<String, CooldownEntry> rebuildCooldowns = new ConcurrentHashMap<>();
    private final AtomicBoolean shuttingDown = new AtomicBoolean(false);
    private final AtomicBoolean reconciling = new AtomicBoolean(false);
    private final AtomicBoolean reconcilePending = new AtomicBoolean(false);
    private final EnvironmentInformerBundle.LifecycleHooks lifecycleHooks;

    @Autowired
    public KubernetesInformerManager(EnvironmentRepository environmentRepository,
                                     ApplicationEventPublisher eventPublisher) {
        this(
                environmentRepository,
                eventPublisher,
                KubernetesInformerManager::createDefaultBundle,
                Executors.newVirtualThreadPerTaskExecutor(),
                Clock.systemUTC(),
                true
        );
    }

    KubernetesInformerManager(EnvironmentRepository environmentRepository,
                              ApplicationEventPublisher eventPublisher,
                              BundleFactory bundleFactory,
                              Executor dispatchExecutor) {
        this(environmentRepository, eventPublisher, bundleFactory, dispatchExecutor, Clock.systemUTC(), false);
    }

    KubernetesInformerManager(EnvironmentRepository environmentRepository,
                              ApplicationEventPublisher eventPublisher,
                              BundleFactory bundleFactory,
                              Executor dispatchExecutor,
                              Clock clock) {
        this(environmentRepository, eventPublisher, bundleFactory, dispatchExecutor, clock, false);
    }

    private KubernetesInformerManager(EnvironmentRepository environmentRepository,
                                      ApplicationEventPublisher eventPublisher,
                                      BundleFactory bundleFactory,
                                      Executor dispatchExecutor,
                                      Clock clock,
                                      boolean ownsExecutor) {
        this.environmentRepository = environmentRepository;
        this.eventPublisher = eventPublisher;
        this.bundleFactory = bundleFactory;
        this.dispatchExecutor = dispatchExecutor;
        this.clock = clock;
        this.ownedExecutor = ownsExecutor && dispatchExecutor instanceof ExecutorService executorService
                ? executorService
                : null;
        this.lifecycleHooks = new EnvironmentInformerBundle.LifecycleHooks() {
            @Override
            public void onBuildJobEvent(PipelineBuildJobEvent event) {
                eventPublisher.publishEvent(event);
            }

            @Override
            public void onApplicationWorkloadEvent(ApplicationWorkloadEvent event) {
                eventPublisher.publishEvent(event);
            }

            @Override
            public void onApplicationRuntimeSpecChanged(ApplicationRuntimeSpecChangedEvent event) {
                eventPublisher.publishEvent(event);
            }

            @Override
            public void onApplicationExpertConfigChanged(ApplicationExpertConfigChangedEvent event) {
                eventPublisher.publishEvent(event);
            }
        };
    }

    private static EnvironmentInformerBundle createDefaultBundle(
            String environmentName,
            EnvironmentInformerBundle.Fingerprint fingerprint,
            Executor dispatchExecutor,
            EnvironmentInformerBundle.LifecycleHooks hooks
    ) {
        Environment.KubernetesApiServer apiServer = Environment.KubernetesApiServer.of(
                fingerprint.apiServerUrl(), fingerprint.token());
        KubernetesClient client = KubernetesClients.forInformer(apiServer);
        try {
            return EnvironmentInformerBundle.startDefault(environmentName, fingerprint, client, dispatchExecutor, hooks);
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
        triggerReconcile();
    }

    @EventListener
    public void onEnvironmentConfigChanged(EnvironmentConfigChangedEvent event) {
        triggerReconcile();
    }

    private void triggerReconcile() {
        if (shuttingDown.get()) {
            return;
        }
        reconcilePending.set(true);
        if (!reconciling.get()) {
            submitReconcile();
        }
    }

    private void submitReconcile() {
        if (shuttingDown.get()) {
            return;
        }
        try {
            dispatchExecutor.execute(this::reconcileEnvironments);
        } catch (RejectedExecutionException _) {
            // Shutting down concurrently.
        }
    }

    @Scheduled(fixedDelay = 30_000)
    public void reconcileEnvironments() {
        if (shuttingDown.get()) {
            return;
        }
        reconcilePending.set(true);
        if (!reconciling.compareAndSet(false, true)) {
            return;
        }
        try {
            do {
                reconcilePending.set(false);
                runReconcileOnce();
            } while (reconcilePending.get() && !shuttingDown.get());
        } finally {
            reconciling.set(false);
            if (reconcilePending.get() && !shuttingDown.get()) {
                submitReconcile();
            }
        }
    }

    private void runReconcileOnce() {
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
                    rebuildCooldowns.remove(existingName);
                    EnvironmentInformerBundle removed = bundles.remove(existingName);
                    closeQuietly(removed);
                }
            }
            rebuildCooldowns.keySet().removeIf(name -> !activeNames.contains(name));
        } catch (Exception exception) {
            log.warn("Failed to reconcile environment informers: {}", exception.getMessage());
        }
    }

    public Optional<List<Pod>> listApplicationPods(Environment environment, String namespace, String applicationName) {
        if (StringUtils.isAnyBlank(namespace, applicationName)) {
            return Optional.empty();
        }
        EnvironmentInformerBundle bundle = ensureBundle(environment);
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
        EnvironmentInformerBundle bundle = ensureBundle(environment);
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
        EnvironmentInformerBundle bundle = ensureBundle(environment);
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
        EnvironmentInformerBundle bundle = ensureBundle(environment);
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
        EnvironmentInformerBundle bundle = ensureBundle(environment);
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
        EnvironmentInformerBundle bundle = ensureBundle(environment);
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
        EnvironmentInformerBundle bundle = ensureBundle(environment);
        if (bundle == null) {
            return Optional.empty();
        }
        return bundle.subscribePipelinePods(jobName, onPodUpdated, onPodDeleted, onUnavailable);
    }

    EnvironmentInformerBundle ensureBundle(Environment environment) {
        if (shuttingDown.get() || environment == null || StringUtils.isBlank(environment.getName())) {
            return null;
        }
        String name = environment.getName();
        EnvironmentInformerBundle.Fingerprint fingerprint = EnvironmentInformerBundle.Fingerprint.of(environment);
        if (fingerprint == null) {
            rebuildCooldowns.remove(name);
            EnvironmentInformerBundle removed = bundles.remove(name);
            closeQuietly(removed);
            return null;
        }

        Instant now = clock.instant();
        EnvironmentInformerBundle existing = bundles.get(name);
        if (existing != null && !existing.isClosed() && existing.fingerprint().equals(fingerprint)) {
            if (!shouldRecycleDegradedBundle(name, fingerprint, existing, now)) {
                return existing;
            }
        } else if (existing == null && isInCooldown(name, fingerprint, now)) {
            return null;
        }

        AtomicReference<EnvironmentInformerBundle> replaced = new AtomicReference<>();
        EnvironmentInformerBundle active = bundles.compute(name, (_, current) -> {
            if (shuttingDown.get()) {
                return null;
            }
            Instant computeNow = clock.instant();
            if (current != null && !current.isClosed() && current.fingerprint().equals(fingerprint)) {
                if (!shouldRecycleDegradedBundle(name, fingerprint, current, computeNow)) {
                    return current;
                }
            } else if (current == null && isInCooldown(name, fingerprint, computeNow)) {
                return null;
            }
            if (current != null) {
                replaced.set(current);
            }
            try {
                EnvironmentInformerBundle created = bundleFactory.create(name, fingerprint, dispatchExecutor, lifecycleHooks);
                // If an informer stopped synchronously during startup (or if RBAC is still missing and stops
                // immediately after), arm a fresh cooldown window so repeated callers do not thrash bundle creation.
                rebuildCooldowns.put(name, new CooldownEntry(fingerprint, computeNow.plus(REBUILD_COOLDOWN)));
                return created;
            } catch (Exception exception) {
                rebuildCooldowns.put(name, new CooldownEntry(fingerprint, computeNow.plus(REBUILD_COOLDOWN)));
                log.warn("Failed to start Kubernetes informers for environment {}: {}", name, exception.getMessage());
                return null;
            }
        });
        closeQuietly(replaced.get());
        return active;
    }

    private boolean isInCooldown(String name, EnvironmentInformerBundle.Fingerprint fingerprint, Instant now) {
        CooldownEntry cooldown = rebuildCooldowns.get(name);
        return cooldown != null
                && cooldown.fingerprint().equals(fingerprint)
                && now.isBefore(cooldown.retryAfter());
    }

    /**
     * Decides whether a bundle whose informer(s) permanently stopped (e.g. HTTP 401/403 before RBAC was applied in
     * the cluster) should be torn down and recreated now. Waits out {@link #REBUILD_COOLDOWN} to avoid hammering a
     * genuinely permission-denied cluster, and never disrupts remaining live informers while SSE subscribers are
     * actively attached to them.
     */
    private boolean shouldRecycleDegradedBundle(String name,
                                                EnvironmentInformerBundle.Fingerprint fingerprint,
                                                EnvironmentInformerBundle bundle,
                                                Instant now) {
        if (!bundle.hasStoppedInformer()) {
            rebuildCooldowns.remove(name);
            return false;
        }
        CooldownEntry cooldown = rebuildCooldowns.compute(name, (_, previous) ->
                (previous != null && previous.fingerprint().equals(fingerprint))
                        ? previous
                        : new CooldownEntry(fingerprint, now.plus(REBUILD_COOLDOWN)));
        if (now.isBefore(cooldown.retryAfter()) || bundle.hasActiveSubscribers()) {
            return false;
        }
        return true;
    }

    int activeBundleCount() {
        return bundles.size();
    }

    @PreDestroy
    public void shutdown() {
        if (!shuttingDown.compareAndSet(false, true)) {
            return;
        }
        List<EnvironmentInformerBundle> toClose = List.copyOf(bundles.values());
        bundles.clear();
        rebuildCooldowns.clear();
        toClose.forEach(KubernetesInformerManager::closeQuietly);
        if (ownedExecutor != null) {
            ownedExecutor.shutdown();
            try {
                if (!ownedExecutor.awaitTermination(5, TimeUnit.SECONDS)) {
                    ownedExecutor.shutdownNow();
                }
            } catch (InterruptedException _) {
                ownedExecutor.shutdownNow();
                Thread.currentThread().interrupt();
            }
        }
    }

    private static void closeQuietly(EnvironmentInformerBundle bundle) {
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
