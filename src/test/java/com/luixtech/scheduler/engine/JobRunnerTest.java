package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.alert.AlertDispatcher;
import com.luixtech.scheduler.auth.CredentialResolver;
import com.luixtech.scheduler.config.SchedulerProperties;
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
import com.luixtech.scheduler.executor.JobExecutor;
import com.luixtech.scheduler.repository.AuthCredentialRepository;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import tools.jackson.databind.ObjectMapper;

import java.util.List;
import java.util.Optional;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.atLeastOnce;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class JobRunnerTest {

    private JobLockManager lockManager;
    private JobDefinitionRepository jobRepo;
    private JobExecutionRepository execRepo;
    private AuthCredentialRepository credRepo;
    private CredentialResolver credResolver;
    private AlertDispatcher alertDispatcher;
    private ExecutorService virtualExecutor;

    @BeforeEach
    void setUp() {
        lockManager = new JobLockManager();
        jobRepo = mock(JobDefinitionRepository.class);
        execRepo = mock(JobExecutionRepository.class);
        credRepo = mock(AuthCredentialRepository.class);
        credResolver = mock(CredentialResolver.class);
        alertDispatcher = mock(AlertDispatcher.class);
        virtualExecutor = Executors.newVirtualThreadPerTaskExecutor();
        when(execRepo.save(any(JobExecution.class))).thenAnswer(inv -> inv.getArgument(0));
        when(jobRepo.save(any(JobDefinition.class))).thenAnswer(inv -> inv.getArgument(0));
    }

    @Test
    void skipsExecutionWhenForbidLockAlreadyHeld() {
        JobDefinition job = JobDefinition.builder()
                .id("job-1")
                .name("demo")
                .enabled(true)
                .scheduleType(ScheduleType.FIXED_RATE)
                .intervalSec(60)
                .timezone("UTC")
                .executorType(ExecutorType.HTTP)
                .concurrencyPolicy(ConcurrencyPolicy.FORBID)
                .build();
        when(jobRepo.findById("job-1")).thenReturn(Optional.of(job));

        // Hold the lock from a simulated previous run
        assertThat(lockManager.tryAcquire("job-1", "prev-run")).isTrue();

        JobExecutor fakeExecutor = new JobExecutor() {
            @Override
            public ExecutorType getType() {
                return ExecutorType.HTTP;
            }

            @Override
            public ExecutionResult execute(ExecutionContext context) {
                throw new AssertionError("Should not execute when locked");
            }
        };

        JobRunner runner = new JobRunner(virtualExecutor, lockManager, jobRepo, execRepo, credRepo, credResolver, new SchedulerProperties(), alertDispatcher, new ObjectMapper(), List.of(fakeExecutor));
        runner.executeSync("job-1", "new-run", TriggerType.SCHEDULED);

        ArgumentCaptor<JobExecution> captor = ArgumentCaptor.forClass(JobExecution.class);
        verify(execRepo).save(captor.capture());
        assertThat(captor.getValue().getStatus()).isEqualTo(ExecutionStatus.SKIPPED);
        assertThat(captor.getValue().getId()).isEqualTo("new-run");
    }

    @Test
    void retriesOnRetryableFailureThenSucceeds() {
        JobDefinition job = JobDefinition.builder()
                .id("job-2")
                .name("retry-demo")
                .enabled(true)
                .scheduleType(ScheduleType.FIXED_RATE)
                .intervalSec(60)
                .timezone("UTC")
                .executorType(ExecutorType.HTTP)
                .concurrencyPolicy(ConcurrencyPolicy.FORBID)
                .maxRetries(1)
                .retryBackoffSec(1)
                .consecutiveFailures(2)
                .build();
        when(jobRepo.findById("job-2")).thenReturn(Optional.of(job));

        AtomicInteger calls = new AtomicInteger();
        JobExecutor flakyExecutor = new JobExecutor() {
            @Override
            public ExecutorType getType() {
                return ExecutorType.HTTP;
            }

            @Override
            public ExecutionResult execute(ExecutionContext context) {
                if (calls.incrementAndGet() == 1) {
                    return ExecutionResult.failed(502, "bad gateway", "502", true);
                }
                return ExecutionResult.succeeded(200, "ok");
            }
        };

        JobRunner runner = new JobRunner(virtualExecutor, lockManager, jobRepo, execRepo, credRepo, credResolver, new SchedulerProperties(), alertDispatcher, new ObjectMapper(), List.of(flakyExecutor));
        runner.executeSync("job-2", "run-1", TriggerType.MANUAL);

        assertThat(calls.get()).isEqualTo(2);
        assertThat(job.getConsecutiveFailures()).isEqualTo(0);
        assertThat(lockManager.isRunning("job-2")).isFalse();
        verify(jobRepo, atLeastOnce()).save(job);
    }

    @Test
    void doesNotRetryNonRetryable4xxFailure() {
        JobDefinition job = JobDefinition.builder()
                .id("job-3")
                .name("no-retry-demo")
                .enabled(true)
                .scheduleType(ScheduleType.FIXED_RATE)
                .intervalSec(60)
                .timezone("UTC")
                .executorType(ExecutorType.HTTP)
                .concurrencyPolicy(ConcurrencyPolicy.ALLOW)
                .maxRetries(3)
                .retryBackoffSec(1)
                .consecutiveFailures(0)
                .build();
        when(jobRepo.findById("job-3")).thenReturn(Optional.of(job));

        AtomicInteger calls = new AtomicInteger();
        JobExecutor clientErrExecutor = new JobExecutor() {
            @Override
            public ExecutorType getType() {
                return ExecutorType.HTTP;
            }

            @Override
            public ExecutionResult execute(ExecutionContext context) {
                calls.incrementAndGet();
                return ExecutionResult.failed(403, "forbidden", "403", false);
            }
        };

        JobRunner runner = new JobRunner(virtualExecutor, lockManager, jobRepo, execRepo, credRepo, credResolver, new SchedulerProperties(), alertDispatcher, new ObjectMapper(), List.of(clientErrExecutor));
        runner.executeSync("job-3", "run-403", TriggerType.SCHEDULED);

        assertThat(calls.get()).isEqualTo(1);
        assertThat(job.getConsecutiveFailures()).isEqualTo(1);
    }

    @Test
    void keepsLockAndRunningStatusWhenAsyncCallbackAccepted() {
        JobDefinition job = JobDefinition.builder()
                .id("job-async")
                .name("long-report")
                .enabled(true)
                .scheduleType(ScheduleType.FIXED_RATE)
                .intervalSec(300)
                .timezone("Europe/Budapest")
                .executorType(ExecutorType.HTTP)
                .executionMode(ExecutionMode.ASYNC_CALLBACK)
                .concurrencyPolicy(ConcurrencyPolicy.FORBID)
                .timeoutSec(600)
                .build();
        when(jobRepo.findById("job-async")).thenReturn(Optional.of(job));

        JobExecutor asyncExecutor = new JobExecutor() {
            @Override
            public ExecutorType getType() {
                return ExecutorType.HTTP;
            }

            @Override
            public ExecutionResult execute(ExecutionContext context) {
                assertThat(context.callbackUrl()).endsWith("/api/callbacks/run-async-1");
                assertThat(context.callbackToken()).isNotBlank();
                return ExecutionResult.accepted(202, "{\"queued\":true}");
            }
        };

        JobRunner runner = new JobRunner(virtualExecutor, lockManager, jobRepo, execRepo, credRepo, credResolver,
                new SchedulerProperties(), alertDispatcher, new ObjectMapper(), List.of(asyncExecutor));
        runner.executeSync("job-async", "run-async-1", TriggerType.MANUAL);

        // Lock remains held until callback or timeout watchdog completes the run
        assertThat(lockManager.isRunning("job-async")).isTrue();
        ArgumentCaptor<JobExecution> captor = ArgumentCaptor.forClass(JobExecution.class);
        verify(execRepo, atLeastOnce()).save(captor.capture());
        JobExecution latest = captor.getValue();
        assertThat(latest.getStatus()).isEqualTo(ExecutionStatus.RUNNING);
        assertThat(latest.getCallbackTokenHash()).isNotBlank();
        assertThat(latest.getFinishedAt()).isNull();
    }
}
