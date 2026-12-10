package com.github.wellch4n.oops.infrastructure.persistence.jpa;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.github.wellch4n.oops.domain.shared.PipelineStatus;
import java.time.LocalDateTime;
import org.junit.jupiter.api.Test;

class PipelinePersistenceAdapterTests {

    @Test
    void terminalStatusUpdatesStampFinishedTime() {
        PipelineRepository jpaRepo = mock(PipelineRepository.class);
        PipelinePersistenceAdapter adapter = new PipelinePersistenceAdapter(jpaRepo);
        when(jpaRepo.updateStatusAndFinishedTimeIfMatch(
                eq("p-1"), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.SUCCEEDED), any(LocalDateTime.class)))
                .thenReturn(1);
        when(jpaRepo.updateStatusMessageAndFinishedTimeIfMatch(
                eq("p-2"), eq(PipelineStatus.RUNNING), eq(PipelineStatus.ERROR), eq("boom"), any(LocalDateTime.class)))
                .thenReturn(1);

        assertEquals(1, adapter.updateStatusIfMatch("p-1", PipelineStatus.ROLLING_OUT, PipelineStatus.SUCCEEDED));
        assertEquals(1, adapter.updateStatusAndMessageIfMatch("p-2", PipelineStatus.RUNNING, PipelineStatus.ERROR, "boom"));

        verify(jpaRepo).updateStatusAndFinishedTimeIfMatch(
                eq("p-1"), eq(PipelineStatus.ROLLING_OUT), eq(PipelineStatus.SUCCEEDED), any(LocalDateTime.class));
        verify(jpaRepo, never()).updateStatusIfMatch("p-1", PipelineStatus.ROLLING_OUT, PipelineStatus.SUCCEEDED);
        verify(jpaRepo).updateStatusMessageAndFinishedTimeIfMatch(
                eq("p-2"), eq(PipelineStatus.RUNNING), eq(PipelineStatus.ERROR), eq("boom"), any(LocalDateTime.class));
        verify(jpaRepo, never()).updateStatusAndMessageIfMatch("p-2", PipelineStatus.RUNNING, PipelineStatus.ERROR, "boom");
    }

    @Test
    void nonTerminalStatusUpdatesLeaveFinishedTimeUntouched() {
        PipelineRepository jpaRepo = mock(PipelineRepository.class);
        PipelinePersistenceAdapter adapter = new PipelinePersistenceAdapter(jpaRepo);
        when(jpaRepo.updateStatusIfMatch("p-1", PipelineStatus.RUNNING, PipelineStatus.DEPLOYING)).thenReturn(1);

        assertEquals(1, adapter.updateStatusIfMatch("p-1", PipelineStatus.RUNNING, PipelineStatus.DEPLOYING));

        verify(jpaRepo).updateStatusIfMatch("p-1", PipelineStatus.RUNNING, PipelineStatus.DEPLOYING);
        verify(jpaRepo, never()).updateStatusAndFinishedTimeIfMatch(any(), any(), any(), any());
    }
}
