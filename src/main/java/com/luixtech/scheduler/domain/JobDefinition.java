package com.luixtech.scheduler.domain;

import com.luixtech.scheduler.domain.enums.ConcurrencyPolicy;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

import java.time.Instant;
import java.time.ZoneId;
import java.util.UUID;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class JobDefinition {

    private String id;

    private String projectGroup;

    private String name;

    @Builder.Default
    private boolean enabled = true;

    private ScheduleType scheduleType;

    private String cronExpr;

    private Integer intervalSec;

    @Builder.Default
    private String timezone = ZoneId.systemDefault().getId();

    private ExecutorType executorType;

    private String targetConfig;

    private String credentialId;

    @Builder.Default
    private ExecutionMode executionMode = ExecutionMode.SYNC;

    @Builder.Default
    private int timeoutSec = 30;

    @Builder.Default
    private int maxRetries = 0;

    @Builder.Default
    private int retryBackoffSec = 5;

    @Builder.Default
    private ConcurrencyPolicy concurrencyPolicy = ConcurrencyPolicy.FORBID;

    @Builder.Default
    private int consecutiveFailures = 0;

    private Instant lastRunAt;

    private Instant nextRunAt;

    private Instant createdAt;

    private Instant updatedAt;

    public void prePersist() {
        if (this.id == null || this.id.isBlank()) {
            this.id = UUID.randomUUID().toString();
        }
        Instant now = Instant.now();
        if (this.createdAt == null) {
            this.createdAt = now;
        }
        this.updatedAt = now;
    }

    public void preUpdate() {
        this.updatedAt = Instant.now();
    }
}
