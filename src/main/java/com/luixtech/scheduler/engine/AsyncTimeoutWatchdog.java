package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.alert.AlertDispatcher;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

import java.time.Duration;
import java.time.Instant;
import java.util.List;

/**
 * Periodically scans {@code RUNNING} {@code ASYNC_CALLBACK} executions and marks overdue runs as {@code TIMEOUT}.
 */
@Component
@RequiredArgsConstructor
@Slf4j
public class AsyncTimeoutWatchdog {

    private final JobExecutionRepository jobExecutionRepository;
    private final JobDefinitionRepository jobDefinitionRepository;
    private final JobLockManager jobLockManager;
    private final AlertDispatcher alertDispatcher;
    private final SchedulerProperties schedulerProperties;

    @Scheduled(fixedDelay = 60_000L, initialDelay = 30_000L)
    @Transactional
    public int scanTimedOutExecutions() {
        List<JobExecution> pendingAsyncRuns =
                jobExecutionRepository.findByStatusAndCallbackTokenHashIsNotNull(ExecutionStatus.RUNNING);
        if (pendingAsyncRuns.isEmpty()) {
            return 0;
        }

        Instant now = Instant.now();
        int timedOutCount = 0;

        for (JobExecution execution : pendingAsyncRuns) {
            JobDefinition job = jobDefinitionRepository.findById(execution.getJobId()).orElse(null);
            int timeoutSec = (job != null && job.getTimeoutSec() > 0)
                    ? job.getTimeoutSec()
                    : schedulerProperties.getEngine().getDefaultTimeoutSec();

            Instant deadline = execution.getStartedAt().plusSeconds(timeoutSec);
            if (now.isAfter(deadline)) {
                execution.setStatus(ExecutionStatus.TIMEOUT);
                execution.setFinishedAt(now);
                execution.setDurationMs(Duration.between(execution.getStartedAt(), now).toMillis());
                execution.setErrorMessage("Async callback timed out: no callback received within " + timeoutSec + "s");
                execution.setCallbackTokenHash(null);
                jobExecutionRepository.save(execution);

                if (job != null) {
                    job.setConsecutiveFailures(job.getConsecutiveFailures() + 1);
                    JobDefinition savedJob = jobDefinitionRepository.save(job);
                    alertDispatcher.notifyFailureAsync(savedJob, execution, savedJob.getConsecutiveFailures());
                }

                jobLockManager.release(execution.getJobId(), execution.getId());
                timedOutCount++;

                log.warn("Async job execution timed out: runId={} jobId={} timeoutSec={}",
                        execution.getId(), execution.getJobId(), timeoutSec);
            }
        }
        return timedOutCount;
    }
}
