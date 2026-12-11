package com.github.wellch4n.oops.infrastructure.kubernetes;

import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.application.event.ApplicationRuntimeSpecChangedEvent;
import com.github.wellch4n.oops.application.service.ApplicationService;
import com.github.wellch4n.oops.infrastructure.lock.NamedLockRegistry;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

class KubernetesRuntimeSpecSyncListenerTests {

    private NamedLockRegistry lockRegistry;
    private ApplicationService applicationService;
    private KubernetesRuntimeSpecSyncListener listener;

    @BeforeEach
    void setUp() {
        lockRegistry = mock(NamedLockRegistry.class);
        applicationService = mock(ApplicationService.class);
        listener = new KubernetesRuntimeSpecSyncListener(lockRegistry, applicationService);
    }

    @Test
    void skipsWhenStickyLeaderLockNotHeldByThisServer() {
        when(lockRegistry.tryAcquire(KubernetesRuntimeSpecSyncListener.LOCK_NAME)).thenReturn(false);

        listener.onApplicationRuntimeSpecChanged(event("uid-1", 2L, 3, "0.5", "1", "512", "1024"));

        verify(applicationService, never()).syncRuntimeSpecFromRuntime(any());
    }

    @Test
    void dropsStaleGenerationsForSameUidAndAcceptsNewerOrRecreatedUid() {
        when(lockRegistry.tryAcquire(KubernetesRuntimeSpecSyncListener.LOCK_NAME)).thenReturn(true);
        when(applicationService.syncRuntimeSpecFromRuntime(any())).thenReturn(true);

        ApplicationRuntimeSpecChangedEvent gen5 = event("uid-1", 5L, 3, "0.5", "1", "512", "1024");
        ApplicationRuntimeSpecChangedEvent staleGen4 = event("uid-1", 4L, 2, "0.5", "1", "512", "512");
        ApplicationRuntimeSpecChangedEvent duplicateGen5 = event("uid-1", 5L, 3, "0.5", "1", "512", "1024");
        ApplicationRuntimeSpecChangedEvent newerGen6 = event("uid-1", 6L, 4, "1", "2", "1024", "2048");
        ApplicationRuntimeSpecChangedEvent recreatedUid = event("uid-2", 1L, 2, "0.5", "1", "512", "1024");

        listener.onApplicationRuntimeSpecChanged(gen5);
        listener.onApplicationRuntimeSpecChanged(staleGen4);
        listener.onApplicationRuntimeSpecChanged(duplicateGen5);
        listener.onApplicationRuntimeSpecChanged(newerGen6);
        listener.onApplicationRuntimeSpecChanged(recreatedUid);

        verify(applicationService).syncRuntimeSpecFromRuntime(gen5);
        verify(applicationService, never()).syncRuntimeSpecFromRuntime(staleGen4);
        verify(applicationService, times(1)).syncRuntimeSpecFromRuntime(duplicateGen5);
        verify(applicationService).syncRuntimeSpecFromRuntime(newerGen6);
        verify(applicationService).syncRuntimeSpecFromRuntime(recreatedUid);
    }

    @Test
    void doesNotRecordGenerationWhenSyncFailsSoSubsequentRetryProceeds() {
        when(lockRegistry.tryAcquire(KubernetesRuntimeSpecSyncListener.LOCK_NAME)).thenReturn(true);
        ApplicationRuntimeSpecChangedEvent gen5 = event("uid-1", 5L, 3, "0.5", "1", "512", "1024");
        when(applicationService.syncRuntimeSpecFromRuntime(gen5))
                .thenThrow(new RuntimeException("transient db error"))
                .thenReturn(true);

        listener.onApplicationRuntimeSpecChanged(gen5);
        listener.onApplicationRuntimeSpecChanged(gen5);

        verify(applicationService, times(2)).syncRuntimeSpecFromRuntime(gen5);
    }

    private static ApplicationRuntimeSpecChangedEvent event(
            String uid, Long generation, Integer replicas,
            String cpuReq, String cpuLim, String memReq, String memLim) {
        return new ApplicationRuntimeSpecChangedEvent(
                "prod", "team", "shop", uid, generation, replicas, cpuReq, cpuLim, memReq, memLim);
    }
}
