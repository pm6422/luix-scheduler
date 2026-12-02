package com.luixtech.scheduler.engine;

import com.luixtech.core.id.TsidGenerator;
import com.luixtech.scheduler.alert.AlertDispatcher;
import com.luixtech.scheduler.auth.CredentialResolver;
import com.luixtech.scheduler.auth.SigningRequestContext;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ConcurrencyPolicy;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import com.luixtech.scheduler.domain.enums.TriggerType;
import com.luixtech.scheduler.executor.ExecutionContext;
import com.luixtech.scheduler.executor.ExecutionResult;
import com.luixtech.scheduler.executor.HttpTargetConfig;
import com.luixtech.scheduler.executor.JobExecutor;
import com.luixtech.scheduler.repository.AuthCredentialRepository;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.stereotype.Component;
import tools.jackson.databind.ObjectMapper;

import java.time.Duration;
import java.time.Instant;
import java.util.Collections;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;

/**
 * Executes jobs asynchronously on Java 25 virtual threads with concurrency protection,
 * credential resolution, exponential backoff retries, async callback dispatch, and execution history persistence.
 */
@Component
@Slf4j
public class JobRunner {

    private final ExecutorService virtualExecutor;
    private final JobLockManager jobLockManager;
    private final JobDefinitionRepository jobDefinitionRepository;
    private final JobExecutionRepository jobExecutionRepository;
    private final AuthCredentialRepository authCredentialRepository;
    private final CredentialResolver credentialResolver;
    private final SchedulerProperties schedulerProperties;
    private final AlertDispatcher alertDispatcher;
    private final ObjectMapper objectMapper;
    private final Map<ExecutorType, JobExecutor> executors;

    public JobRunner(@Qualifier("jobExecutionVirtualExecutor") ExecutorService virtualExecutor,
                     JobLockManager jobLockManager,
                     JobDefinitionRepository jobDefinitionRepository,
                     JobExecutionRepository jobExecutionRepository,
                     AuthCredentialRepository authCredentialRepository,
                     CredentialResolver credentialResolver,
                     SchedulerProperties schedulerProperties,
                     AlertDispatcher alertDispatcher,
                     ObjectMapper objectMapper,
                     List<JobExecutor> executorList) {
        this.virtualExecutor = virtualExecutor;
        this.jobLockManager = jobLockManager;
        this.jobDefinitionRepository = jobDefinitionRepository;
        this.jobExecutionRepository = jobExecutionRepository;
        this.authCredentialRepository = authCredentialRepository;
        this.credentialResolver = credentialResolver;
        this.schedulerProperties = schedulerProperties;
        this.alertDispatcher = alertDispatcher;
        this.objectMapper = objectMapper;
        Map<ExecutorType, JobExecutor> map = new EnumMap<>(ExecutorType.class);
        for (JobExecutor executor : executorList) {
            if (executor != null) {
                map.put(executor.getType(), executor);
            }
        }
        this.executors = Map.copyOf(map);
    }

    /**
     * Submits a job run asynchronously on a virtual thread and immediately returns its initial runId.
     */
    public String triggerAsync(String jobId, TriggerType triggerType) {
        String initialRunId = TsidGenerator.nextIdString();
        virtualExecutor.submit(() -> executeSync(jobId, initialRunId, triggerType));
        return initialRunId;
    }

    /**
     * Synchronous execution entry point (runs inside a virtual thread in production, callable directly in tests).
     */
    public void executeSync(String jobId, String initialRunId, TriggerType initialTriggerType) {
        JobDefinition job = jobDefinitionRepository.findById(jobId).orElse(null);
        if (job == null) {
            log.warn("Job {} no longer exists, skipping trigger", jobId);
            return;
        }

        boolean acquiredLock = false;
        String currentLockOwner = initialRunId;
        if (job.getConcurrencyPolicy() == ConcurrencyPolicy.FORBID) {
            acquiredLock = jobLockManager.tryAcquire(jobId, initialRunId);
            if (!acquiredLock) {
                Instant now = Instant.now();
                JobExecution skipped = JobExecution.builder()
                        .id(initialRunId)
                        .jobId(jobId)
                        .triggerType(initialTriggerType)
                        .status(ExecutionStatus.SKIPPED)
                        .attempt(1)
                        .errorMessage("Previous execution is still running; skipped due to FORBID concurrency policy")
                        .startedAt(now)
                        .finishedAt(now)
                        .durationMs(0L)
                        .build();
                jobExecutionRepository.save(skipped);
                log.info("Job [{}] skipped due to FORBID concurrency policy (runId={})", job.getName(), initialRunId);
                return;
            }
        }

        RunOutcome outcome = null;
        try {
            outcome = runWithRetries(job, initialRunId, initialTriggerType, acquiredLock);
            currentLockOwner = outcome.lastRunId();
        } finally {
            if (acquiredLock && (outcome == null || !outcome.awaitingCallback())) {
                jobLockManager.release(jobId, currentLockOwner);
            }
        }
    }

    private RunOutcome runWithRetries(JobDefinition job,
                                      String initialRunId,
                                      TriggerType initialTriggerType,
                                      boolean holdsLock) {
        int maxAttempts = Math.max(1, 1 + Math.max(0, job.getMaxRetries()));
        int backoffBaseSec = Math.max(1, job.getRetryBackoffSec());
        boolean asyncCallbackMode = job.getExecutionMode() == ExecutionMode.ASYNC_CALLBACK;

        Instant firstStartedAt = Instant.now();
        boolean finalSuccess = false;
        boolean awaitingCallback = false;
        String lockOwner = initialRunId;
        JobExecution lastExecution = null;

        for (int attempt = 1; attempt <= maxAttempts; attempt++) {
            String runId = (attempt == 1) ? initialRunId : TsidGenerator.nextIdString();
            if (holdsLock && !runId.equals(lockOwner)) {
                jobLockManager.replaceOwner(job.getId(), lockOwner, runId);
                lockOwner = runId;
            }

            TriggerType triggerType = (attempt == 1) ? initialTriggerType : TriggerType.RETRY;
            Instant attemptStart = Instant.now();
            if (attempt == 1) {
                firstStartedAt = attemptStart;
            }

            String callbackToken = asyncCallbackMode ? CallbackTokenHelper.generateToken() : null;
            String callbackUrl = asyncCallbackMode ? buildCallbackUrl(runId) : null;
            String callbackTokenHash = asyncCallbackMode ? CallbackTokenHelper.sha256Hex(callbackToken) : null;

            JobExecution execution = JobExecution.builder()
                    .id(runId)
                    .jobId(job.getId())
                    .triggerType(triggerType)
                    .status(ExecutionStatus.RUNNING)
                    .attempt(attempt)
                    .callbackTokenHash(callbackTokenHash)
                    .startedAt(attemptStart)
                    .build();
            jobExecutionRepository.save(execution);

            ExecutionResult result = dispatchSingleAttempt(job, runId, triggerType, attempt, callbackUrl, callbackToken);

            if (asyncCallbackMode && result.status() == ExecutionStatus.RUNNING) {
                execution.setHttpStatus(result.httpStatus());
                execution.setResponseSnippet(result.responseSnippet());
                jobExecutionRepository.save(execution);
                awaitingCallback = true;
                log.info("Job [{}] runId={} accepted for async callback (httpStatus={})",
                        job.getName(), runId, result.httpStatus());
                break;
            }

            Instant finishedAt = Instant.now();
            execution.setStatus(result.status());
            execution.setHttpStatus(result.httpStatus());
            execution.setResponseSnippet(result.responseSnippet());
            execution.setErrorMessage(result.errorMessage());
            execution.setCallbackTokenHash(null);
            execution.setFinishedAt(finishedAt);
            execution.setDurationMs(Duration.between(attemptStart, finishedAt).toMillis());
            jobExecutionRepository.save(execution);
            lastExecution = execution;

            log.info("Job [{}] runId={} attempt={}/{} finished with status={} httpStatus={} duration={}ms",
                    job.getName(), runId, attempt, maxAttempts,
                    result.status(), result.httpStatus(), execution.getDurationMs());

            if (result.status() == ExecutionStatus.SUCCEEDED) {
                finalSuccess = true;
                break;
            }

            boolean canRetry = result.retryable() && attempt < maxAttempts;
            if (!canRetry) {
                break;
            }

            long sleepSec = backoffBaseSec * (1L << Math.min(attempt - 1, 10));
            log.info("Job [{}] scheduling retry attempt {}/{} after {}s backoff",
                    job.getName(), attempt + 1, maxAttempts, sleepSec);
            try {
                Thread.sleep(Duration.ofSeconds(sleepSec));
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                log.warn("Job [{}] retry backoff interrupted", job.getName());
                break;
            }
        }

        updateJobPostRunState(job.getId(), initialTriggerType, firstStartedAt, finalSuccess, awaitingCallback, lastExecution);
        return new RunOutcome(lockOwner, awaitingCallback);
    }

    private ExecutionResult dispatchSingleAttempt(JobDefinition job,
                                                  String runId,
                                                  TriggerType triggerType,
                                                  int attempt,
                                                  String callbackUrl,
                                                  String callbackToken) {
        JobExecutor executor = executors.get(job.getExecutorType());
        if (executor == null) {
            return ExecutionResult.failed(null, null,
                    "No executor registered for type: " + job.getExecutorType(), false);
        }

        Map<String, String> authHeaders = Collections.emptyMap();
        if (job.getExecutorType() == ExecutorType.HTTP
                && job.getCredentialId() != null && !job.getCredentialId().isBlank()) {
            try {
                AuthCredential credential = authCredentialRepository.findById(job.getCredentialId())
                        .orElseThrow(() -> new IllegalStateException("Credential not found: " + job.getCredentialId()));
                SigningRequestContext signingContext = buildSigningContext(job);
                authHeaders = credentialResolver.resolveHeaders(credential, signingContext);
            } catch (Exception e) {
                return ExecutionResult.failed(null, null, "Credential resolution failed: " + e.getMessage(), false);
            }
        }

        try {
            return executor.execute(new ExecutionContext(
                    runId, job, authHeaders, triggerType, attempt, callbackUrl, callbackToken));
        } catch (Exception e) {
            log.error("Unhandled exception executing job [{}] runId={}", job.getName(), runId, e);
            return ExecutionResult.failed(null, null,
                    "Unhandled error: " + e.getClass().getSimpleName() + ": " + e.getMessage(), false);
        }
    }

    private String buildCallbackUrl(String runId) {
        String baseUrl = schedulerProperties.getUrl().getAppUrl();
        if (baseUrl == null || baseUrl.isBlank()) {
            baseUrl = "http://localhost:3005";
        }
        String normalized = baseUrl.endsWith("/") ? baseUrl.substring(0, baseUrl.length() - 1) : baseUrl;
        return normalized + "/api/callbacks/" + runId;
    }

    private SigningRequestContext buildSigningContext(JobDefinition job) {
        if (job.getExecutorType() != ExecutorType.HTTP || job.getTargetConfig() == null || job.getTargetConfig().isBlank()) {
            return null;
        }
        try {
            HttpTargetConfig target = objectMapper.readValue(job.getTargetConfig(), HttpTargetConfig.class);
            String method = (target.getMethod() == null || target.getMethod().isBlank()) ? "POST" : target.getMethod();
            return new SigningRequestContext(method, target.getUrl(), target.getBody());
        } catch (Exception e) {
            return null;
        }
    }

    private void updateJobPostRunState(String jobId,
                                       TriggerType triggerType,
                                       Instant lastRunAt,
                                       boolean succeeded,
                                       boolean awaitingCallback,
                                       JobExecution lastExecution) {
        jobDefinitionRepository.findById(jobId).ifPresent(latest -> {
            int previousFailures = latest.getConsecutiveFailures();
            latest.setLastRunAt(lastRunAt);
            if (!awaitingCallback) {
                if (succeeded) {
                    latest.setConsecutiveFailures(0);
                } else {
                    latest.setConsecutiveFailures(previousFailures + 1);
                }
            }

            if (latest.getScheduleType() == ScheduleType.ONCE && triggerType == TriggerType.SCHEDULED) {
                latest.setEnabled(false);
                latest.setNextRunAt(null);
            } else if (latest.isEnabled()) {
                try {
                    latest.setNextRunAt(CronScheduleHelper.computeNextRunAt(latest, Instant.now()));
                } catch (Exception e) {
                    log.warn("Could not compute nextRunAt for job {}: {}", jobId, e.getMessage());
                }
            }
            JobDefinition saved = jobDefinitionRepository.save(latest);
            if (!awaitingCallback && lastExecution != null) {
                if (!succeeded) {
                    alertDispatcher.notifyFailureAsync(saved, lastExecution, saved.getConsecutiveFailures());
                } else if (previousFailures > 0) {
                    alertDispatcher.notifyRecoveredAsync(saved, lastExecution, previousFailures);
                }
            }
        });
    }

    private record RunOutcome(String lastRunId, boolean awaitingCallback) {
    }
}
