package com.luixtech.scheduler.domain;

import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.TriggerType;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

import java.time.Instant;
import java.util.UUID;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class JobExecution {

    private String id;

    private String jobId;

    private TriggerType triggerType;

    private ExecutionStatus status;

    @Builder.Default
    private int attempt = 1;

    private Integer httpStatus;

    private String responseSnippet;

    private String errorMessage;

    private String callbackTokenHash;

    private Instant startedAt;

    private Instant finishedAt;

    private Long durationMs;

    public void prePersist() {
        if (this.id == null || this.id.isBlank()) {
            this.id = UUID.randomUUID().toString();
        }
        if (this.startedAt == null) {
            this.startedAt = Instant.now();
        }
    }
}
