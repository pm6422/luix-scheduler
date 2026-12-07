package com.luixtech.scheduler.service;

import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.PageResult;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.Map;
import java.util.function.Function;
import java.util.stream.Collectors;

@Service
@RequiredArgsConstructor
@Slf4j
public class ExecutionService {

    private final JobExecutionRepository jobExecutionRepository;
    private final JobDefinitionRepository jobDefinitionRepository;
    private final SchedulerProperties schedulerProperties;
    private final MessageHelper messages;

    @Transactional(readOnly = true)
    public PageResult<ExecutionView> findPage(String jobId, ExecutionStatus status, int page, int size) {
        int safePage = Math.max(0, page);
        int safeSize = Math.min(100, Math.max(10, size));
        Map<String, JobDefinition> jobsById = jobDefinitionRepository.findAll().stream()
                .collect(Collectors.toMap(j -> j.getId(), Function.identity(), (a, b) -> a));

        String trimmedJobId = (jobId != null && !jobId.isBlank()) ? jobId.trim() : null;
        PageResult<JobExecution> result = jobExecutionRepository.findPage(trimmedJobId, status, safePage, safeSize);

        return result.map(exec -> toView(exec, jobsById.get(exec.getJobId())));
    }

    @Transactional(readOnly = true)
    public ExecutionView getById(String runId) {
        JobExecution exec = jobExecutionRepository.findById(runId)
                .orElseThrow(() -> new IllegalArgumentException(messages.get("executions.error.notFound", runId)));
        JobDefinition job = jobDefinitionRepository.findById(exec.getJobId()).orElse(null);
        return toView(exec, job);
    }

    @Transactional(readOnly = true)
    public boolean hasRunningExecutions() {
        return jobExecutionRepository.countByStatus(ExecutionStatus.RUNNING) > 0;
    }

    @Transactional
    public void deleteById(String runId) {
        JobExecution exec = jobExecutionRepository.findById(runId)
                .orElseThrow(() -> new IllegalArgumentException(messages.get("executions.error.notFound", runId)));
        if (exec.getStatus() == ExecutionStatus.RUNNING) {
            throw new IllegalStateException("Cannot delete a running execution log.");
        }
        jobExecutionRepository.deleteByIdExcludingStatus(runId, ExecutionStatus.RUNNING);
    }

    @Transactional(readOnly = true)
    public CleanupPreview previewCleanup(String jobId, ExecutionStatus status, Integer olderThanHours) {
        String trimmedJobId = normalizeJobId(jobId);
        Instant cutoff = resolveCutoff(olderThanHours);
        long count = jobExecutionRepository.countMatchingForCleanup(trimmedJobId, status, cutoff);
        int retentionDays = schedulerProperties.getEngine().getExecutionRetentionDays();
        return new CleanupPreview(count, retentionDays);
    }

    @Transactional
    public int cleanup(String jobId, ExecutionStatus status, Integer olderThanHours) {
        String trimmedJobId = normalizeJobId(jobId);
        Instant cutoff = resolveCutoff(olderThanHours);
        int deleted = jobExecutionRepository.deleteMatchingForCleanup(trimmedJobId, status, cutoff);
        if (deleted > 0) {
            log.info("Cleaned up {} execution logs (jobId={}, status={}, olderThanHours={}).",
                    deleted, trimmedJobId, status, olderThanHours);
        }
        return deleted;
    }

    private static String normalizeJobId(String jobId) {
        return (jobId != null && !jobId.isBlank()) ? jobId.trim() : null;
    }

    private static Instant resolveCutoff(Integer olderThanHours) {
        if (olderThanHours == null || olderThanHours <= 0) {
            return null;
        }
        return Instant.now().minus(olderThanHours, ChronoUnit.HOURS);
    }

    private ExecutionView toView(JobExecution execution, JobDefinition job) {
        return new ExecutionView(
                execution,
                job != null ? job.getName() : messages.get("common.deletedJob"),
                job != null ? job.getProjectGroup() : "-",
                job != null ? job.getExecutorType() : null
        );
    }

    public record ExecutionView(
            JobExecution execution,
            String jobName,
            String projectGroup,
            ExecutorType executorType
    ) {
    }

    public record CleanupPreview(
            long matchedCount,
            int retentionDays
    ) {
    }
}
