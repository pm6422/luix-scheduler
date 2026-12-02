package com.luixtech.scheduler.service;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.engine.DynamicSchedulerRegistry;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.stream.Collectors;

@Service
@RequiredArgsConstructor
public class DashboardService {

        private final JobDefinitionRepository jobDefinitionRepository;
        private final JobExecutionRepository jobExecutionRepository;
        private final DynamicSchedulerRegistry dynamicSchedulerRegistry;
        private final MessageHelper messages;

        @Transactional(readOnly = true)
        public DashboardStats getStats() {
                long totalJobs = jobDefinitionRepository.count();
                long enabledJobs = jobDefinitionRepository.countByEnabledTrue();
                int runningCount = dynamicSchedulerRegistry.getRunningCount();

                Instant since24h = Instant.now().minus(24, ChronoUnit.HOURS);
                long executions24h = jobExecutionRepository.countByStartedAtAfter(since24h);
                long succeeded24h = jobExecutionRepository.countByStatusAndStartedAtAfter(ExecutionStatus.SUCCEEDED,
                                since24h);
                long failed24h = jobExecutionRepository.countByStatusInAndStartedAtAfter(
                                List.of(ExecutionStatus.FAILED, ExecutionStatus.TIMEOUT), since24h);

                long terminal24h = succeeded24h + failed24h;
                String successRate24h = terminal24h == 0
                                ? "--"
                                : String.format("%.1f%%", (succeeded24h * 100.0) / terminal24h);

                List<JobDefinition> upcomingJobs = jobDefinitionRepository
                                .findTop5ByEnabledTrueAndNextRunAtIsNotNullOrderByNextRunAtAsc();

                Map<String, JobDefinition> jobsById = jobDefinitionRepository.findAll().stream()
                                .collect(Collectors.toMap(j -> j.getId(), Function.identity(), (a, b) -> a));

                List<ExecutionService.ExecutionView> recentFailures = jobExecutionRepository
                                .findTop10ByStatusInOrderByStartedAtDesc(
                                                List.of(ExecutionStatus.FAILED, ExecutionStatus.TIMEOUT))
                                .stream()
                                .map(e -> {
                                        JobDefinition j = jobsById.get(e.getJobId());
                                        return new ExecutionService.ExecutionView(
                                                        e,
                                                        j != null ? j.getName() : messages.get("common.deletedJob"),
                                                        j != null ? j.getProjectGroup() : "-",
                                                        j != null ? j.getExecutorType() : null);
                                })
                                .toList();

                return new DashboardStats(
                                totalJobs,
                                enabledJobs,
                                runningCount,
                                executions24h,
                                succeeded24h,
                                failed24h,
                                successRate24h,
                                upcomingJobs,
                                recentFailures);
        }

        public record DashboardStats(
                        long totalJobs,
                        long enabledJobs,
                        int runningCount,
                        long executions24h,
                        long succeeded24h,
                        long failed24h,
                        String successRate24h,
                        List<JobDefinition> upcomingJobs,
                        List<ExecutionService.ExecutionView> recentFailures) {
        }
}
