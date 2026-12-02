package com.luixtech.scheduler.alert;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;

public record AlertPayload(
        JobDefinition job,
        JobExecution execution,
        int consecutiveFailures,
        String detailUrl
) {
}
