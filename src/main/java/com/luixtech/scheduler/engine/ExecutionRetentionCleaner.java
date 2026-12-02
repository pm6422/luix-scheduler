package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Transactional;

import java.time.Instant;
import java.time.temporal.ChronoUnit;

/**
 * Periodically purges expired {@code job_execution} history rows while preserving any {@code RUNNING} records.
 */
@Component
@RequiredArgsConstructor
@Slf4j
public class ExecutionRetentionCleaner {

    private final JobExecutionRepository jobExecutionRepository;
    private final SchedulerProperties schedulerProperties;

    @Scheduled(cron = "0 30 3 * * *")
    @Transactional
    public int purgeExpiredExecutions() {
        int retentionDays = schedulerProperties.getEngine().getExecutionRetentionDays();
        if (retentionDays <= 0) {
            return 0;
        }
        Instant cutoff = Instant.now().minus(retentionDays, ChronoUnit.DAYS);
        int deleted = jobExecutionRepository.deleteOlderThanExcludingStatus(cutoff, ExecutionStatus.RUNNING);
        if (deleted > 0) {
            log.info("Purged {} expired job_execution records older than {} days (before {})",
                    deleted, retentionDays, cutoff);
        }
        return deleted;
    }
}
