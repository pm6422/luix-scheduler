package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.time.Duration;
import java.time.Instant;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class ExecutionRetentionCleanerTest {

    @Test
    void purgesRecordsOlderThanRetentionDaysExcludingRunning() {
        JobExecutionRepository repo = mock(JobExecutionRepository.class);
        SchedulerProperties props = new SchedulerProperties();
        props.getEngine().setExecutionRetentionDays(30);
        when(repo.deleteOlderThanExcludingStatus(any(Instant.class), eq(ExecutionStatus.RUNNING))).thenReturn(42);

        ExecutionRetentionCleaner cleaner = new ExecutionRetentionCleaner(repo, props);
        Instant before = Instant.now();
        int deleted = cleaner.purgeExpiredExecutions();

        assertThat(deleted).isEqualTo(42);
        ArgumentCaptor<Instant> cutoffCaptor = ArgumentCaptor.forClass(Instant.class);
        verify(repo).deleteOlderThanExcludingStatus(cutoffCaptor.capture(), eq(ExecutionStatus.RUNNING));
        long daysAgo = Duration.between(cutoffCaptor.getValue(), before).toDays();
        assertThat(daysAgo).isBetween(29L, 30L);
    }

    @Test
    void skipsPurgeWhenRetentionDaysNonPositive() {
        JobExecutionRepository repo = mock(JobExecutionRepository.class);
        SchedulerProperties props = new SchedulerProperties();
        props.getEngine().setExecutionRetentionDays(0);

        ExecutionRetentionCleaner cleaner = new ExecutionRetentionCleaner(repo, props);
        assertThat(cleaner.purgeExpiredExecutions()).isEqualTo(0);
        verify(repo, never()).deleteOlderThanExcludingStatus(any(), any());
    }
}
