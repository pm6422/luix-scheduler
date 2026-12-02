package com.luixtech.scheduler.service;

import com.luixtech.scheduler.alert.AlertDispatcher;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.engine.CallbackTokenHelper;
import com.luixtech.scheduler.engine.JobLockManager;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import com.luixtech.scheduler.repository.JobExecutionRepository;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

import java.time.Duration;
import java.time.Instant;
import java.util.Locale;

@Service
@RequiredArgsConstructor
@Slf4j
public class AsyncCallbackService {

    private static final int MAX_SNIPPET_CHARS = 4096;

    private final JobExecutionRepository jobExecutionRepository;
    private final JobDefinitionRepository jobDefinitionRepository;
    private final JobLockManager jobLockManager;
    private final AlertDispatcher alertDispatcher;

    @Transactional
    public CallbackResponse handleCallback(String runId, String rawToken, CallbackPayload payload) {
        JobExecution execution = jobExecutionRepository.findById(runId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Execution not found: " + runId));

        if (execution.getStatus() != ExecutionStatus.RUNNING) {
            throw new ResponseStatusException(HttpStatus.CONFLICT,
                    "Execution already finalized with status: " + execution.getStatus());
        }

        if (!CallbackTokenHelper.matches(rawToken, execution.getCallbackTokenHash())) {
            throw new ResponseStatusException(HttpStatus.UNAUTHORIZED, "Invalid or missing callback token");
        }

        ExecutionStatus targetStatus = resolveStatus(payload);
        Instant finishedAt = Instant.now();
        long durationMs = Duration.between(execution.getStartedAt(), finishedAt).toMillis();

        execution.setStatus(targetStatus);
        execution.setFinishedAt(finishedAt);
        execution.setDurationMs(durationMs);
        execution.setCallbackTokenHash(null);

        if (payload != null && payload.httpStatus() != null) {
            execution.setHttpStatus(payload.httpStatus());
        }
        if (payload != null && payload.message() != null && !payload.message().isBlank()) {
            execution.setResponseSnippet(truncate(payload.message()));
        }
        if (targetStatus == ExecutionStatus.FAILED) {
            String err = (payload != null && payload.error() != null && !payload.error().isBlank())
                    ? payload.error()
                    : (payload != null && payload.message() != null && !payload.message().isBlank()
                    ? payload.message()
                    : "Downstream reported FAILED");
            execution.setErrorMessage(err);
        } else {
            execution.setErrorMessage(null);
        }

        jobExecutionRepository.save(execution);

        jobDefinitionRepository.findById(execution.getJobId()).ifPresent(job -> {
            int previousFailures = job.getConsecutiveFailures();
            if (targetStatus == ExecutionStatus.SUCCEEDED) {
                job.setConsecutiveFailures(0);
            } else {
                job.setConsecutiveFailures(previousFailures + 1);
            }
            var savedJob = jobDefinitionRepository.save(job);
            if (targetStatus == ExecutionStatus.FAILED) {
                alertDispatcher.notifyFailureAsync(savedJob, execution, savedJob.getConsecutiveFailures());
            } else if (targetStatus == ExecutionStatus.SUCCEEDED && previousFailures > 0) {
                alertDispatcher.notifyRecoveredAsync(savedJob, execution, previousFailures);
            }
        });

        jobLockManager.release(execution.getJobId(), execution.getId());

        log.info("Async callback finalized runId={} jobId={} status={} duration={}ms",
                runId, execution.getJobId(), targetStatus, durationMs);

        return new CallbackResponse(runId, targetStatus.name(), durationMs);
    }

    private ExecutionStatus resolveStatus(CallbackPayload payload) {
        if (payload == null || payload.status() == null || payload.status().isBlank()) {
            if (payload != null && payload.error() != null && !payload.error().isBlank()) {
                return ExecutionStatus.FAILED;
            }
            return ExecutionStatus.SUCCEEDED;
        }
        String normalized = payload.status().trim().toUpperCase(Locale.ROOT);
        return switch (normalized) {
            case "SUCCEEDED", "SUCCESS", "OK", "COMPLETED" -> ExecutionStatus.SUCCEEDED;
            case "FAILED", "FAILURE", "ERROR" -> ExecutionStatus.FAILED;
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST,
                    "Unsupported callback status: " + payload.status() + " (expected SUCCEEDED or FAILED)");
        };
    }

    private String truncate(String text) {
        if (text.length() <= MAX_SNIPPET_CHARS) {
            return text;
        }
        return text.substring(0, MAX_SNIPPET_CHARS) + "\n...[truncated]";
    }

    public record CallbackPayload(
            String status,
            String message,
            String error,
            Integer httpStatus
    ) {
    }

    public record CallbackResponse(
            String runId,
            String status,
            long durationMs
    ) {
    }
}
