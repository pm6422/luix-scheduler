package com.luixtech.scheduler.executor;

import com.luixtech.scheduler.domain.enums.ExecutorType;

/**
 * Pluggable executor contract for dispatching scheduled jobs (e.g. HTTP REST/Webhook).
 */
public interface JobExecutor {

    ExecutorType getType();

    ExecutionResult execute(ExecutionContext context);
}
