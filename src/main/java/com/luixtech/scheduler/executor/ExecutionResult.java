package com.luixtech.scheduler.executor;

import com.luixtech.scheduler.domain.enums.ExecutionStatus;

public record ExecutionResult(
        ExecutionStatus status,
        Integer httpStatus,
        String responseSnippet,
        String errorMessage,
        boolean retryable
) {

    public static ExecutionResult succeeded(Integer httpStatus, String responseSnippet) {
        return new ExecutionResult(ExecutionStatus.SUCCEEDED, httpStatus, responseSnippet, null, false);
    }

    public static ExecutionResult accepted(Integer httpStatus, String responseSnippet) {
        return new ExecutionResult(ExecutionStatus.RUNNING, httpStatus, responseSnippet, null, false);
    }

    public static ExecutionResult failed(Integer httpStatus, String responseSnippet, String errorMessage, boolean retryable) {
        return new ExecutionResult(ExecutionStatus.FAILED, httpStatus, responseSnippet, errorMessage, retryable);
    }

    public static ExecutionResult timeout(String errorMessage) {
        return new ExecutionResult(ExecutionStatus.TIMEOUT, null, null, errorMessage, true);
    }
}
