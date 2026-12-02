package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.TriggerType;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.DisposableBean;
import org.springframework.boot.ApplicationArguments;
import org.springframework.boot.ApplicationRunner;
import org.springframework.scheduling.concurrent.ThreadPoolTaskScheduler;
import org.springframework.scheduling.support.CronTrigger;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.util.List;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ScheduledFuture;

/**
 * In-memory dynamic scheduler registry backed by PostgreSQL {@code job_definition}.
 * Loads enabled jobs at startup and hot-reloads schedules immediately upon console edits.
 */
@Component
@RequiredArgsConstructor
@Slf4j
public class DynamicSchedulerRegistry implements ApplicationRunner, DisposableBean {

    private final ThreadPoolTaskScheduler jobTaskScheduler;
    private final JobDefinitionRepository jobDefinitionRepository;
    private final JobRunner jobRunner;
    private final JobLockManager jobLockManager;

    private final ConcurrentHashMap<String, ScheduledFuture<?>> scheduledFutures = new ConcurrentHashMap<>();

    @Override
    public void run(ApplicationArguments args) {
        List<JobDefinition> enabledJobs = jobDefinitionRepository.findByEnabledTrue();
        log.info("Loading {} enabled jobs into DynamicSchedulerRegistry...", enabledJobs.size());
        for (JobDefinition job : enabledJobs) {
            try {
                scheduleOrReschedule(job);
            } catch (Exception e) {
                log.error("Failed to schedule job [{}] ({}): {}", job.getName(), job.getId(), e.getMessage());
            }
        }
    }

    public void scheduleOrReschedule(JobDefinition job) {
        cancel(job.getId());

        if (!job.isEnabled()) {
            if (job.getNextRunAt() != null) {
                job.setNextRunAt(null);
                jobDefinitionRepository.save(job);
            }
            return;
        }

        Runnable triggerTask = () -> jobRunner.triggerAsync(job.getId(), TriggerType.SCHEDULED);
        Instant now = Instant.now();
        ScheduledFuture<?> future = null;
        Instant nextRunAt = null;

        switch (job.getScheduleType()) {
            case CRON -> {
                ZoneId zone = CronScheduleHelper.parseZone(job.getTimezone());
                CronTrigger trigger = new CronTrigger(job.getCronExpr().trim(), zone);
                future = jobTaskScheduler.schedule(triggerTask, trigger);
                nextRunAt = CronScheduleHelper.computeNextRunAt(job, now);
            }
            case FIXED_RATE -> {
                int intervalSec = job.getIntervalSec();
                Instant firstStart = now.plusSeconds(intervalSec);
                future = jobTaskScheduler.scheduleAtFixedRate(triggerTask, firstStart, Duration.ofSeconds(intervalSec));
                nextRunAt = firstStart;
            }
            case ONCE -> {
                Instant targetTime = job.getNextRunAt() != null ? job.getNextRunAt() : now.plusSeconds(5);
                if (targetTime.isBefore(now)) {
                    log.info("ONCE job [{}] target time {} is in the past; disabling", job.getName(), targetTime);
                    job.setEnabled(false);
                    job.setNextRunAt(null);
                    jobDefinitionRepository.save(job);
                    return;
                }
                future = jobTaskScheduler.schedule(triggerTask, targetTime);
                nextRunAt = targetTime;
            }
        }

        if (future != null) {
            scheduledFutures.put(job.getId(), future);
            job.setNextRunAt(nextRunAt);
            jobDefinitionRepository.save(job);
            log.info("Scheduled job [{}] ({}) type={} nextRunAt={}",
                    job.getName(), job.getId(), job.getScheduleType(), nextRunAt);
        }
    }

    public void cancel(String jobId) {
        ScheduledFuture<?> existing = scheduledFutures.remove(jobId);
        if (existing != null) {
            existing.cancel(false);
            log.info("Cancelled scheduled task for job {}", jobId);
        }
    }

    public String triggerNow(String jobId) {
        return jobRunner.triggerAsync(jobId, TriggerType.MANUAL);
    }

    public boolean isScheduled(String jobId) {
        ScheduledFuture<?> f = scheduledFutures.get(jobId);
        return f != null && !f.isCancelled() && !f.isDone();
    }

    public boolean isRunning(String jobId) {
        return jobLockManager.isRunning(jobId);
    }

    public int getRunningCount() {
        return jobLockManager.activeCount();
    }

    @Override
    public void destroy() {
        scheduledFutures.values().forEach(f -> f.cancel(false));
        scheduledFutures.clear();
    }
}
