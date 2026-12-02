package com.luixtech.scheduler.service;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.PageResult;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.Map;
import java.util.function.Function;
import java.util.stream.Collectors;

@Service
@RequiredArgsConstructor
public class ExecutionService {

    private final JobExecutionRepository jobExecutionRepository;
    private final JobDefinitionRepository jobDefinitionRepository;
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
}
