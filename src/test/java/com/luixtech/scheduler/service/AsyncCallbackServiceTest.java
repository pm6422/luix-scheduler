package com.luixtech.scheduler.service;

import com.luixtech.scheduler.alert.AlertDispatcher;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.engine.CallbackTokenHelper;
import com.luixtech.scheduler.engine.JobLockManager;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

import java.time.Instant;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class AsyncCallbackServiceTest {

    private JobExecutionRepository execRepo;
    private JobDefinitionRepository jobRepo;
    private JobLockManager lockManager;
    private AsyncCallbackService service;

    @BeforeEach
    void setUp() {
        execRepo = mock(JobExecutionRepository.class);
        jobRepo = mock(JobDefinitionRepository.class);
        lockManager = new JobLockManager();
        when(execRepo.save(any(JobExecution.class))).thenAnswer(inv -> inv.getArgument(0));
        when(jobRepo.save(any(JobDefinition.class))).thenAnswer(inv -> inv.getArgument(0));
        service = new AsyncCallbackService(execRepo, jobRepo, lockManager, mock(AlertDispatcher.class));
    }

    @Test
    void finalizesSucceededCallbackBurnsTokenAndReleasesLock() {
        String rawToken = CallbackTokenHelper.generateToken();
        JobExecution exec = JobExecution.builder()
                .id("run-async-1")
                .jobId("job-1")
                .status(ExecutionStatus.RUNNING)
                .callbackTokenHash(CallbackTokenHelper.sha256Hex(rawToken))
                .startedAt(Instant.now().minusSeconds(12))
                .build();
        JobDefinition job = JobDefinition.builder()
                .id("job-1")
                .consecutiveFailures(3)
                .build();

        lockManager.tryAcquire("job-1", "run-async-1");
        when(execRepo.findById("run-async-1")).thenReturn(Optional.of(exec));
        when(jobRepo.findById("job-1")).thenReturn(Optional.of(job));

        AsyncCallbackService.CallbackResponse resp = service.handleCallback(
                "run-async-1",
                rawToken,
                new AsyncCallbackService.CallbackPayload("SUCCEEDED", "Synced 500 records", null, 200));

        assertThat(resp.status()).isEqualTo("SUCCEEDED");
        assertThat(exec.getStatus()).isEqualTo(ExecutionStatus.SUCCEEDED);
        assertThat(exec.getCallbackTokenHash()).isNull();
        assertThat(exec.getResponseSnippet()).isEqualTo("Synced 500 records");
        assertThat(exec.getFinishedAt()).isNotNull();
        assertThat(job.getConsecutiveFailures()).isEqualTo(0);
        assertThat(lockManager.isRunning("job-1")).isFalse();
    }

    @Test
    void finalizesFailedCallbackAndIncrementsFailureCount() {
        String rawToken = CallbackTokenHelper.generateToken();
        JobExecution exec = JobExecution.builder()
                .id("run-async-2")
                .jobId("job-2")
                .status(ExecutionStatus.RUNNING)
                .callbackTokenHash(CallbackTokenHelper.sha256Hex(rawToken))
                .startedAt(Instant.now().minusSeconds(5))
                .build();
        JobDefinition job = JobDefinition.builder()
                .id("job-2")
                .consecutiveFailures(1)
                .build();

        lockManager.tryAcquire("job-2", "run-async-2");
        when(execRepo.findById("run-async-2")).thenReturn(Optional.of(exec));
        when(jobRepo.findById("job-2")).thenReturn(Optional.of(job));

        service.handleCallback(
                "run-async-2",
                rawToken,
                new AsyncCallbackService.CallbackPayload("FAILED", null, "Downstream OOM", null));

        assertThat(exec.getStatus()).isEqualTo(ExecutionStatus.FAILED);
        assertThat(exec.getErrorMessage()).isEqualTo("Downstream OOM");
        assertThat(exec.getCallbackTokenHash()).isNull();
        assertThat(job.getConsecutiveFailures()).isEqualTo(2);
        assertThat(lockManager.isRunning("job-2")).isFalse();
    }

    @Test
    void rejectsInvalidTokenWith401AndDuplicateWith409() {
        String rawToken = CallbackTokenHelper.generateToken();
        JobExecution running = JobExecution.builder()
                .id("run-3")
                .jobId("job-3")
                .status(ExecutionStatus.RUNNING)
                .callbackTokenHash(CallbackTokenHelper.sha256Hex(rawToken))
                .startedAt(Instant.now())
                .build();
        when(execRepo.findById("run-3")).thenReturn(Optional.of(running));

        assertThatThrownBy(() -> service.handleCallback("run-3", "wrong-token", null))
                .isInstanceOf(ResponseStatusException.class)
                .satisfies(e -> assertThat(((ResponseStatusException) e).getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED));

        running.setStatus(ExecutionStatus.SUCCEEDED);
        assertThatThrownBy(() -> service.handleCallback("run-3", rawToken, null))
                .isInstanceOf(ResponseStatusException.class)
                .satisfies(e -> assertThat(((ResponseStatusException) e).getStatusCode()).isEqualTo(HttpStatus.CONFLICT));
    }
}
