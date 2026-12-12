package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.infrastructure.lock.NamedLockRegistry;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;
import org.springframework.context.event.EventListener;
import org.springframework.stereotype.Component;

/**
 * Syncs live Kubernetes StatefulSet expert config changes ({@code serviceAccountName}, OOPS-managed
 * {@code priorityClassName}, and OOPS-managed hostname node affinity) back into OOPS's persisted
 * {@code application_expert_config} table.
 *
 * <p>In a multi-server deployment every server runs its own informers and receives every {@code onUpdate}. Acquiring
 * the sticky {@value #LOCK_NAME} lock ensures only one leader server writes back to MySQL, while DB-level
 * {@code PESSIMISTIC_WRITE} locking in the persistence layer serializes updates across environments and concurrent
 * HTTP {@code PUT /expert-config} requests.
 */
@Slf4j
@Component
public class KubernetesExpertConfigSyncListener {

    static final String LOCK_NAME = "oops:sync:expert-config";

    private record GenerationStamp(String uid, long generation) {
    }

    private final NamedLockRegistry lockRegistry;
    private final ApplicationService applicationService;
    private final ConcurrentHashMap<String, GenerationStamp> lastSyncedGenerations = new ConcurrentHashMap<>();
    private final ConcurrentHashMap<String, Object> perWorkloadMonitors = new ConcurrentHashMap<>();

    public KubernetesExpertConfigSyncListener(NamedLockRegistry lockRegistry, ApplicationService applicationService) {
        this.lockRegistry = lockRegistry;
        this.applicationService = applicationService;
    }

    @EventListener
    public void onApplicationExpertConfigChanged(ApplicationExpertConfigChangedEvent event) {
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
                boolean updated = applicationService.syncExpertConfigFromRuntime(event);
                recordSyncedGeneration(workloadKey, event.uid(), event.generation());
                if (updated) {
                    log.info(
                            "Synced expert config from cluster for {}/{} in env={} (sa={}, priority={}, nodes={})",
                            event.namespace(), event.applicationName(), event.environment(),
                            event.serviceAccountName(),
                            event.priorityManaged() ? event.priority() : "<unmanaged>",
                            event.nodeNamesManaged() ? event.nodeNames() : "<unmanaged>");
                }
            } catch (Exception exception) {
                log.warn("Failed to sync expert config from cluster for {}/{} in env={}: {}",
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
