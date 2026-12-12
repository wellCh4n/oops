package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.event.ApplicationExpertConfigChangedEvent;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.infrastructure.lock.NamedLockRegistry;
import java.util.List;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class KubernetesExpertConfigSyncListenerTests {

    private NamedLockRegistry lockRegistry;
    private ApplicationService applicationService;
    private KubernetesExpertConfigSyncListener listener;

    @BeforeEach
    void setUp() {
        lockRegistry = mock(NamedLockRegistry.class);
        applicationService = mock(ApplicationService.class);
        listener = new KubernetesExpertConfigSyncListener(lockRegistry, applicationService);
    }

    @Test
    void skipsWhenStickyLeaderLockNotHeldByThisServer() {
        when(lockRegistry.tryAcquire(KubernetesExpertConfigSyncListener.LOCK_NAME)).thenReturn(false);

        listener.onApplicationExpertConfigChanged(event("uid-1", 2L, "app-sa", "HIGH", List.of("node-a")));

        verify(applicationService, never()).syncExpertConfigFromRuntime(any());
    }

    @Test
    void dropsStaleGenerationsForSameUidAndAcceptsNewerOrRecreatedUid() {
        when(lockRegistry.tryAcquire(KubernetesExpertConfigSyncListener.LOCK_NAME)).thenReturn(true);
        when(applicationService.syncExpertConfigFromRuntime(any())).thenReturn(true);

        ApplicationExpertConfigChangedEvent gen5 = event("uid-1", 5L, "sa-a", "HIGH", List.of("node-a"));
        ApplicationExpertConfigChangedEvent staleGen4 = event("uid-1", 4L, "sa-old", "NORMAL", List.of());
        ApplicationExpertConfigChangedEvent duplicateGen5 = event("uid-1", 5L, "sa-a", "HIGH", List.of("node-a"));
        ApplicationExpertConfigChangedEvent newerGen6 = event("uid-1", 6L, "sa-b", "LOW", List.of("node-b"));
        ApplicationExpertConfigChangedEvent recreatedUid = event("uid-2", 1L, "sa-c", "NORMAL", List.of());

        listener.onApplicationExpertConfigChanged(gen5);
        listener.onApplicationExpertConfigChanged(staleGen4);
        listener.onApplicationExpertConfigChanged(duplicateGen5);
        listener.onApplicationExpertConfigChanged(newerGen6);
        listener.onApplicationExpertConfigChanged(recreatedUid);

        verify(applicationService).syncExpertConfigFromRuntime(gen5);
        verify(applicationService, never()).syncExpertConfigFromRuntime(staleGen4);
        verify(applicationService, times(1)).syncExpertConfigFromRuntime(duplicateGen5);
        verify(applicationService).syncExpertConfigFromRuntime(newerGen6);
        verify(applicationService).syncExpertConfigFromRuntime(recreatedUid);
    }

    @Test
    void doesNotRecordGenerationWhenSyncFailsSoSubsequentRetryProceeds() {
        when(lockRegistry.tryAcquire(KubernetesExpertConfigSyncListener.LOCK_NAME)).thenReturn(true);
        ApplicationExpertConfigChangedEvent gen5 = event("uid-1", 5L, "sa-a", "HIGH", List.of("node-a"));
        when(applicationService.syncExpertConfigFromRuntime(gen5))
                .thenThrow(new RuntimeException("transient db error"))
                .thenReturn(true);

        listener.onApplicationExpertConfigChanged(gen5);
        listener.onApplicationExpertConfigChanged(gen5);

        verify(applicationService, times(2)).syncExpertConfigFromRuntime(gen5);
    }

    private static ApplicationExpertConfigChangedEvent event(
            String uid, Long generation, String sa, String priority, List<String> nodes) {
        return new ApplicationExpertConfigChangedEvent(
                "prod", "team", "shop", uid, generation, sa, true, priority, true, nodes);
    }
}
