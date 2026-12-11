package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.infrastructure.lock.NamedLockRegistry;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.context.event.EventListener;
import org.springframework.stereotype.Component;

/**
 * Syncs live Kubernetes StatefulSet runtime spec changes ({@code replicas} and main-container CPU/memory
 * requests/limits) back into OOPS's persisted {@code application_runtime_spec} table.
 *
 * <p>In a multi-server deployment every server runs its own informers and receives every {@code onUpdate}. Acquiring
 * the sticky {@value #LOCK_NAME} lock ensures only one leader server writes back to MySQL, while DB-level
 * {@code PESSIMISTIC_WRITE} locking in the persistence layer serializes updates across environments and concurrent
 * HTTP {@code PUT /runtime-spec} requests.
 */
@Slf4j
@Component
public class KubernetesRuntimeSpecSyncListener {

    static final String LOCK_NAME = "oops:sync:runtime-spec";

    private record GenerationStamp(String uid, long generation) {
    }

    private final NamedLockRegistry lockRegistry;
    private final ApplicationService applicationService;
    private final ConcurrentHashMap<String, GenerationStamp> lastSyncedGenerations = new ConcurrentHashMap<>();
    private final ConcurrentHashMap<String, Object> perWorkloadMonitors = new ConcurrentHashMap<>();

    public KubernetesRuntimeSpecSyncListener(NamedLockRegistry lockRegistry, ApplicationService applicationService) {
        this.lockRegistry = lockRegistry;
        this.applicationService = applicationService;
    }

    @EventListener
    public void onApplicationRuntimeSpecChanged(ApplicationRuntimeSpecChangedEvent event) {
        if (event == null || StringUtils.isAnyBlank(event.environment(), event.namespace(), event.applicationName())) {
            return;
        }
        if (!lockRegistry.tryAcquire(LOCK_NAME)) {
            return;
        }
        String workloadKey = event.environment() + "/" + event.namespace() + "/" + event.applicationName();
        Object monitor = perWorkloadMonitors.computeIfAbsent(workloadKey, _ -> new Object());
        synchronized (monitor) {
            if (isStaleGeneration(workloadKey, event.uid(), event.generation())) {
                return;
            }
            try {
                boolean updated = applicationService.syncRuntimeSpecFromRuntime(event);
                recordSyncedGeneration(workloadKey, event.uid(), event.generation());
                if (updated) {
                    log.info(
                            "Synced runtime spec from cluster for {}/{} in env={} (replicas={}, cpu={}/{}, memory={}/{})",
                            event.namespace(), event.applicationName(), event.environment(),
                            event.replicas(), event.cpuRequest(), event.cpuLimit(),
                            event.memoryRequest(), event.memoryLimit());
                }
            } catch (Exception exception) {
                log.warn("Failed to sync runtime spec from cluster for {}/{} in env={}: {}",
                        event.namespace(), event.applicationName(), event.environment(), exception.getMessage());
            }
        }
    }

    private boolean isStaleGeneration(String workloadKey, String uid, Long generation) {
        if (generation == null) {
            return false;
        }
        GenerationStamp previous = lastSyncedGenerations.get(workloadKey);
        return previous != null
                && Objects.equals(previous.uid(), uid)
                && generation <= previous.generation();
    }

    private void recordSyncedGeneration(String workloadKey, String uid, Long generation) {
        if (generation == null) {
            return;
        }
        lastSyncedGenerations.put(workloadKey, new GenerationStamp(uid, generation));
    }
}
