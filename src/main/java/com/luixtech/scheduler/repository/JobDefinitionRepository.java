package com.luixtech.scheduler.repository;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.ConcurrencyPolicy;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import com.luixtech.scheduler.jooq.tables.records.JobDefinitionRecord;
import lombok.RequiredArgsConstructor;
import org.jooq.DSLContext;
import org.jooq.JSONB;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

import static com.luixtech.scheduler.jooq.Tables.JOB_DEFINITION;
import static com.luixtech.scheduler.repository.JooqSupport.toInstant;
import static com.luixtech.scheduler.repository.JooqSupport.toOffsetDateTime;

@Repository
@RequiredArgsConstructor
public class JobDefinitionRepository {

    private final DSLContext dsl;

    public Optional<JobDefinition> findById(String id) {
        return dsl.selectFrom(JOB_DEFINITION)
                .where(JOB_DEFINITION.ID.eq(id))
                .fetchOptional(this::toDomain);
    }

    public List<JobDefinition> findAll() {
        return dsl.selectFrom(JOB_DEFINITION)
                .fetch(this::toDomain);
    }

    public List<JobDefinition> findByEnabledTrue() {
        return dsl.selectFrom(JOB_DEFINITION)
                .where(JOB_DEFINITION.ENABLED.isTrue())
                .fetch(this::toDomain);
    }

    public List<JobDefinition> findAllByOrderByProjectGroupAscNameAsc() {
        return dsl.selectFrom(JOB_DEFINITION)
                .orderBy(JOB_DEFINITION.PROJECT_GROUP.asc(), JOB_DEFINITION.NAME.asc())
                .fetch(this::toDomain);
    }

    public long count() {
        return dsl.fetchCount(JOB_DEFINITION);
    }

    public long countByEnabledTrue() {
        return dsl.fetchCount(JOB_DEFINITION, JOB_DEFINITION.ENABLED.isTrue());
    }

    public long countByCredentialId(String credentialId) {
        return dsl.fetchCount(JOB_DEFINITION, JOB_DEFINITION.CREDENTIAL_ID.eq(credentialId));
    }

    public List<JobDefinition> findTop5ByEnabledTrueAndNextRunAtIsNotNullOrderByNextRunAtAsc() {
        return dsl.selectFrom(JOB_DEFINITION)
                .where(JOB_DEFINITION.ENABLED.isTrue()
                        .and(JOB_DEFINITION.NEXT_RUN_AT.isNotNull()))
                .orderBy(JOB_DEFINITION.NEXT_RUN_AT.asc())
                .limit(5)
                .fetch(this::toDomain);
    }

    public List<String> findDistinctProjectGroups() {
        return dsl.selectDistinct(JOB_DEFINITION.PROJECT_GROUP)
                .from(JOB_DEFINITION)
                .orderBy(JOB_DEFINITION.PROJECT_GROUP.asc())
                .fetch(JOB_DEFINITION.PROJECT_GROUP);
    }

    public JobDefinition save(JobDefinition job) {
        if (job.getId() == null || job.getId().isBlank() || job.getCreatedAt() == null) {
            job.prePersist();
        } else {
            job.preUpdate();
        }
        JSONB targetConfig = job.getTargetConfig() != null ? JSONB.jsonb(job.getTargetConfig()) : JSONB.jsonb("{}");
        dsl.insertInto(JOB_DEFINITION)
                .set(JOB_DEFINITION.ID, job.getId())
                .set(JOB_DEFINITION.PROJECT_GROUP, job.getProjectGroup())
                .set(JOB_DEFINITION.NAME, job.getName())
                .set(JOB_DEFINITION.ENABLED, job.isEnabled())
                .set(JOB_DEFINITION.SCHEDULE_TYPE, job.getScheduleType().name())
                .set(JOB_DEFINITION.CRON_EXPR, job.getCronExpr())
                .set(JOB_DEFINITION.INTERVAL_SEC, job.getIntervalSec())
                .set(JOB_DEFINITION.TIMEZONE, job.getTimezone())
                .set(JOB_DEFINITION.EXECUTOR_TYPE, job.getExecutorType().name())
                .set(JOB_DEFINITION.TARGET_CONFIG, targetConfig)
                .set(JOB_DEFINITION.CREDENTIAL_ID, job.getCredentialId())
                .set(JOB_DEFINITION.EXECUTION_MODE, job.getExecutionMode().name())
                .set(JOB_DEFINITION.TIMEOUT_SEC, job.getTimeoutSec())
                .set(JOB_DEFINITION.MAX_RETRIES, job.getMaxRetries())
                .set(JOB_DEFINITION.RETRY_BACKOFF_SEC, job.getRetryBackoffSec())
                .set(JOB_DEFINITION.CONCURRENCY_POLICY, job.getConcurrencyPolicy().name())
                .set(JOB_DEFINITION.CONSECUTIVE_FAILURES, job.getConsecutiveFailures())
                .set(JOB_DEFINITION.LAST_RUN_AT, toOffsetDateTime(job.getLastRunAt()))
                .set(JOB_DEFINITION.NEXT_RUN_AT, toOffsetDateTime(job.getNextRunAt()))
                .set(JOB_DEFINITION.CREATED_AT, toOffsetDateTime(job.getCreatedAt()))
                .set(JOB_DEFINITION.UPDATED_AT, toOffsetDateTime(job.getUpdatedAt()))
                .onConflict(JOB_DEFINITION.ID)
                .doUpdate()
                .set(JOB_DEFINITION.PROJECT_GROUP, job.getProjectGroup())
                .set(JOB_DEFINITION.NAME, job.getName())
                .set(JOB_DEFINITION.ENABLED, job.isEnabled())
                .set(JOB_DEFINITION.SCHEDULE_TYPE, job.getScheduleType().name())
                .set(JOB_DEFINITION.CRON_EXPR, job.getCronExpr())
                .set(JOB_DEFINITION.INTERVAL_SEC, job.getIntervalSec())
                .set(JOB_DEFINITION.TIMEZONE, job.getTimezone())
                .set(JOB_DEFINITION.EXECUTOR_TYPE, job.getExecutorType().name())
                .set(JOB_DEFINITION.TARGET_CONFIG, targetConfig)
                .set(JOB_DEFINITION.CREDENTIAL_ID, job.getCredentialId())
                .set(JOB_DEFINITION.EXECUTION_MODE, job.getExecutionMode().name())
                .set(JOB_DEFINITION.TIMEOUT_SEC, job.getTimeoutSec())
                .set(JOB_DEFINITION.MAX_RETRIES, job.getMaxRetries())
                .set(JOB_DEFINITION.RETRY_BACKOFF_SEC, job.getRetryBackoffSec())
                .set(JOB_DEFINITION.CONCURRENCY_POLICY, job.getConcurrencyPolicy().name())
                .set(JOB_DEFINITION.CONSECUTIVE_FAILURES, job.getConsecutiveFailures())
                .set(JOB_DEFINITION.LAST_RUN_AT, toOffsetDateTime(job.getLastRunAt()))
                .set(JOB_DEFINITION.NEXT_RUN_AT, toOffsetDateTime(job.getNextRunAt()))
                .set(JOB_DEFINITION.UPDATED_AT, toOffsetDateTime(job.getUpdatedAt()))
                .execute();
        return job;
    }

    public void deleteById(String id) {
        dsl.deleteFrom(JOB_DEFINITION)
                .where(JOB_DEFINITION.ID.eq(id))
                .execute();
    }

    private JobDefinition toDomain(JobDefinitionRecord r) {
        return JobDefinition.builder()
                .id(r.getId())
                .projectGroup(r.getProjectGroup())
                .name(r.getName())
                .enabled(Boolean.TRUE.equals(r.getEnabled()))
                .scheduleType(ScheduleType.valueOf(r.getScheduleType()))
                .cronExpr(r.getCronExpr())
                .intervalSec(r.getIntervalSec())
                .timezone(r.getTimezone())
                .executorType(ExecutorType.valueOf(r.getExecutorType()))
                .targetConfig(r.getTargetConfig() != null ? r.getTargetConfig().data() : null)
                .credentialId(r.getCredentialId())
                .executionMode(ExecutionMode.valueOf(r.getExecutionMode()))
                .timeoutSec(r.getTimeoutSec() != null ? r.getTimeoutSec() : 30)
                .maxRetries(r.getMaxRetries() != null ? r.getMaxRetries() : 0)
                .retryBackoffSec(r.getRetryBackoffSec() != null ? r.getRetryBackoffSec() : 5)
                .concurrencyPolicy(ConcurrencyPolicy.valueOf(r.getConcurrencyPolicy()))
                .consecutiveFailures(r.getConsecutiveFailures() != null ? r.getConsecutiveFailures() : 0)
                .lastRunAt(toInstant(r.getLastRunAt()))
                .nextRunAt(toInstant(r.getNextRunAt()))
                .createdAt(toInstant(r.getCreatedAt()))
                .updatedAt(toInstant(r.getUpdatedAt()))
                .build();
    }
}
