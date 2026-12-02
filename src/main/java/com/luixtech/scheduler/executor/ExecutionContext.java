package com.luixtech.scheduler.executor;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.TriggerType;

import java.util.Map;

public record ExecutionContext(
        String runId,
        JobDefinition job,
        Map<String, String> authHeaders,
        TriggerType triggerType,
        int attempt,
        String callbackUrl,
        String callbackToken
) {

    public ExecutionContext(String runId,
                            JobDefinition job,
                            Map<String, String> authHeaders,
                            TriggerType triggerType,
                            int attempt) {
        this(runId, job, authHeaders, triggerType, attempt, null, null);
    }
}
