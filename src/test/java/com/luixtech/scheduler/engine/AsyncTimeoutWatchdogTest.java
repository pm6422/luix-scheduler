package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.alert.AlertDispatcher;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AsyncTimeoutWatchdogTest {

    private JobExecutionRepository execRepo;
    private JobDefinitionRepository jobRepo;
    private JobLockManager lockManager;
    private AsyncTimeoutWatchdog watchdog;

    @BeforeEach
    void setUp() {
        execRepo = mock(JobExecutionRepository.class);
        jobRepo = mock(JobDefinitionRepository.class);
        lockManager = new JobLockManager();
        when(execRepo.save(any(JobExecution.class))).thenAnswer(inv -> inv.getArgument(0));
        when(jobRepo.save(any(JobDefinition.class))).thenAnswer(inv -> inv.getArgument(0));
        watchdog = new AsyncTimeoutWatchdog(execRepo, jobRepo, lockManager, mock(AlertDispatcher.class),
                new SchedulerProperties());
    }

    @Test
    void marksOverdueAsyncRunsTimedOutAndLeavesFreshRunsRunning() {
        JobDefinition overdueJob = JobDefinition.builder().id("job-old").timeoutSec(60).consecutiveFailures(0).build();
        JobDefinition freshJob = JobDefinition.builder().id("job-fresh").timeoutSec(300).consecutiveFailures(0).build();

        JobExecution overdueExec = JobExecution.builder()
                .id("run-old")
                .jobId("job-old")
                .status(ExecutionStatus.RUNNING)
                .callbackTokenHash("hash-1")
                .startedAt(Instant.now().minusSeconds(120))
                .build();
        JobExecution freshExec = JobExecution.builder()
                .id("run-fresh")
                .jobId("job-fresh")
                .status(ExecutionStatus.RUNNING)
                .callbackTokenHash("hash-2")
                .startedAt(Instant.now().minusSeconds(10))
                .build();

        lockManager.tryAcquire("job-old", "run-old");
        lockManager.tryAcquire("job-fresh", "run-fresh");

        when(execRepo.findByStatusAndCallbackTokenHashIsNotNull(ExecutionStatus.RUNNING))
                .thenReturn(List.of(overdueExec, freshExec));
        when(jobRepo.findById("job-old")).thenReturn(Optional.of(overdueJob));
        when(jobRepo.findById("job-fresh")).thenReturn(Optional.of(freshJob));

        int count = watchdog.scanTimedOutExecutions();

        assertThat(count).isEqualTo(1);
        assertThat(overdueExec.getStatus()).isEqualTo(ExecutionStatus.TIMEOUT);
        assertThat(overdueExec.getCallbackTokenHash()).isNull();
        assertThat(overdueExec.getErrorMessage()).contains("60s");
        assertThat(overdueJob.getConsecutiveFailures()).isEqualTo(1);
        assertThat(lockManager.isRunning("job-old")).isFalse();

        assertThat(freshExec.getStatus()).isEqualTo(ExecutionStatus.RUNNING);
        assertThat(freshExec.getCallbackTokenHash()).isEqualTo("hash-2");
        assertThat(lockManager.isRunning("job-fresh")).isTrue();
    }
}
