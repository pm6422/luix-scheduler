package com.luixtech.scheduler.repository;

import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.PageResult;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.TriggerType;
import com.luixtech.scheduler.jooq.tables.records.JobExecutionRecord;
import lombok.RequiredArgsConstructor;
import org.jooq.Condition;
import org.jooq.DSLContext;
import org.jooq.impl.DSL;
import org.springframework.stereotype.Repository;

import java.time.Instant;
import java.util.Collection;
import java.util.List;
import java.util.Optional;

import static com.luixtech.scheduler.jooq.Tables.JOB_EXECUTION;
import static com.luixtech.scheduler.repository.JooqSupport.toInstant;
import static com.luixtech.scheduler.repository.JooqSupport.toOffsetDateTime;

@Repository
@RequiredArgsConstructor
public class JobExecutionRepository {

    private final DSLContext dsl;

    public Optional<JobExecution> findById(String id) {
        return dsl.selectFrom(JOB_EXECUTION)
                .where(JOB_EXECUTION.ID.eq(id))
                .fetchOptional(this::toDomain);
    }

    public PageResult<JobExecution> findPage(String jobId, ExecutionStatus status, int page, int size) {
        Condition condition = DSL.noCondition();
        if (jobId != null && !jobId.isBlank()) {
            condition = condition.and(JOB_EXECUTION.JOB_ID.eq(jobId));
        }
        if (status != null) {
            condition = condition.and(JOB_EXECUTION.STATUS.eq(status.name()));
        }

        long total = dsl.fetchCount(JOB_EXECUTION, condition);
        List<JobExecution> rows = total == 0
                ? List.of()
                : dsl.selectFrom(JOB_EXECUTION)
                        .where(condition)
                        .orderBy(JOB_EXECUTION.STARTED_AT.desc())
                        .limit(size)
                        .offset((long) page * size)
                        .fetch(this::toDomain);
        return new PageResult<>(rows, page, size, total);
    }

    public List<JobExecution> findTop10ByStatusInOrderByStartedAtDesc(Collection<ExecutionStatus> statuses) {
        if (statuses == null || statuses.isEmpty()) {
            return List.of();
        }
        List<String> statusNames = statuses.stream().map(s -> s.name()).toList();
        return dsl.selectFrom(JOB_EXECUTION)
                .where(JOB_EXECUTION.STATUS.in(statusNames))
                .orderBy(JOB_EXECUTION.STARTED_AT.desc())
                .limit(10)
                .fetch(this::toDomain);
    }

    public long countByStartedAtAfter(Instant since) {
        return dsl.fetchCount(JOB_EXECUTION,
                JOB_EXECUTION.STARTED_AT.gt(toOffsetDateTime(since)));
    }

    public long countByStatusAndStartedAtAfter(ExecutionStatus status, Instant since) {
        return dsl.fetchCount(JOB_EXECUTION,
                JOB_EXECUTION.STATUS.eq(status.name())
                        .and(JOB_EXECUTION.STARTED_AT.gt(toOffsetDateTime(since))));
    }

    public long countByStatusInAndStartedAtAfter(Collection<ExecutionStatus> statuses, Instant since) {
        if (statuses == null || statuses.isEmpty()) {
            return 0L;
        }
        List<String> statusNames = statuses.stream().map(s -> s.name()).toList();
        return dsl.fetchCount(JOB_EXECUTION,
                JOB_EXECUTION.STATUS.in(statusNames)
                        .and(JOB_EXECUTION.STARTED_AT.gt(toOffsetDateTime(since))));
    }

    public long countByStatus(ExecutionStatus status) {
        return dsl.fetchCount(JOB_EXECUTION, JOB_EXECUTION.STATUS.eq(status.name()));
    }

    public List<JobExecution> findByStatusAndCallbackTokenHashIsNotNull(ExecutionStatus status) {
        return dsl.selectFrom(JOB_EXECUTION)
                .where(JOB_EXECUTION.STATUS.eq(status.name())
                        .and(JOB_EXECUTION.CALLBACK_TOKEN_HASH.isNotNull()))
                .fetch(this::toDomain);
    }

    public JobExecution save(JobExecution execution) {
        execution.prePersist();
        dsl.insertInto(JOB_EXECUTION)
                .set(JOB_EXECUTION.ID, execution.getId())
                .set(JOB_EXECUTION.JOB_ID, execution.getJobId())
                .set(JOB_EXECUTION.TRIGGER_TYPE, execution.getTriggerType().name())
                .set(JOB_EXECUTION.STATUS, execution.getStatus().name())
                .set(JOB_EXECUTION.ATTEMPT, execution.getAttempt())
                .set(JOB_EXECUTION.HTTP_STATUS, execution.getHttpStatus())
                .set(JOB_EXECUTION.RESPONSE_SNIPPET, execution.getResponseSnippet())
                .set(JOB_EXECUTION.ERROR_MESSAGE, execution.getErrorMessage())
                .set(JOB_EXECUTION.CALLBACK_TOKEN_HASH, execution.getCallbackTokenHash())
                .set(JOB_EXECUTION.STARTED_AT, toOffsetDateTime(execution.getStartedAt()))
                .set(JOB_EXECUTION.FINISHED_AT, toOffsetDateTime(execution.getFinishedAt()))
                .set(JOB_EXECUTION.DURATION_MS, execution.getDurationMs())
                .onConflict(JOB_EXECUTION.ID)
                .doUpdate()
                .set(JOB_EXECUTION.JOB_ID, execution.getJobId())
                .set(JOB_EXECUTION.TRIGGER_TYPE, execution.getTriggerType().name())
                .set(JOB_EXECUTION.STATUS, execution.getStatus().name())
                .set(JOB_EXECUTION.ATTEMPT, execution.getAttempt())
                .set(JOB_EXECUTION.HTTP_STATUS, execution.getHttpStatus())
                .set(JOB_EXECUTION.RESPONSE_SNIPPET, execution.getResponseSnippet())
                .set(JOB_EXECUTION.ERROR_MESSAGE, execution.getErrorMessage())
                .set(JOB_EXECUTION.CALLBACK_TOKEN_HASH, execution.getCallbackTokenHash())
                .set(JOB_EXECUTION.STARTED_AT, toOffsetDateTime(execution.getStartedAt()))
                .set(JOB_EXECUTION.FINISHED_AT, toOffsetDateTime(execution.getFinishedAt()))
                .set(JOB_EXECUTION.DURATION_MS, execution.getDurationMs())
                .execute();
        return execution;
    }

    public int deleteOlderThanExcludingStatus(Instant cutoff, ExecutionStatus runningStatus) {
        return dsl.deleteFrom(JOB_EXECUTION)
                .where(JOB_EXECUTION.STARTED_AT.lt(toOffsetDateTime(cutoff))
                        .and(JOB_EXECUTION.STATUS.ne(runningStatus.name())))
                .execute();
    }

    public int deleteByIdExcludingStatus(String id, ExecutionStatus excludedStatus) {
        return dsl.deleteFrom(JOB_EXECUTION)
                .where(JOB_EXECUTION.ID.eq(id)
                        .and(JOB_EXECUTION.STATUS.ne(excludedStatus.name())))
                .execute();
    }

    public long countMatchingForCleanup(String jobId, ExecutionStatus status, Instant cutoff) {
        if (status == ExecutionStatus.RUNNING) {
            return 0L;
        }
        return dsl.fetchCount(JOB_EXECUTION, buildCleanupCondition(jobId, status, cutoff));
    }

    public int deleteMatchingForCleanup(String jobId, ExecutionStatus status, Instant cutoff) {
        if (status == ExecutionStatus.RUNNING) {
            return 0;
        }
        return dsl.deleteFrom(JOB_EXECUTION)
                .where(buildCleanupCondition(jobId, status, cutoff))
                .execute();
    }

    private Condition buildCleanupCondition(String jobId, ExecutionStatus status, Instant cutoff) {
        Condition condition = JOB_EXECUTION.STATUS.ne(ExecutionStatus.RUNNING.name());
        if (jobId != null && !jobId.isBlank()) {
            condition = condition.and(JOB_EXECUTION.JOB_ID.eq(jobId.trim()));
        }
        if (status != null) {
            condition = condition.and(JOB_EXECUTION.STATUS.eq(status.name()));
        }
        if (cutoff != null) {
            condition = condition.and(JOB_EXECUTION.STARTED_AT.lt(toOffsetDateTime(cutoff)));
        }
        return condition;
    }

    private JobExecution toDomain(JobExecutionRecord r) {
        return JobExecution.builder()
                .id(r.getId())
                .jobId(r.getJobId())
                .triggerType(TriggerType.valueOf(r.getTriggerType()))
                .status(ExecutionStatus.valueOf(r.getStatus()))
                .attempt(r.getAttempt() != null ? r.getAttempt() : 1)
                .httpStatus(r.getHttpStatus())
                .responseSnippet(r.getResponseSnippet())
                .errorMessage(r.getErrorMessage())
                .callbackTokenHash(r.getCallbackTokenHash())
                .startedAt(toInstant(r.getStartedAt()))
                .finishedAt(toInstant(r.getFinishedAt()))
                .durationMs(r.getDurationMs())
                .build();
    }
}
