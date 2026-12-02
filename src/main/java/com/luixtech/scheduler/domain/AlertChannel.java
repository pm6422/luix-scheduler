package com.luixtech.scheduler.domain;

import com.luixtech.scheduler.domain.enums.AlertChannelType;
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
public class AlertChannel {

    private String id;

    private String name;

    private AlertChannelType channelType;

    private String configEncrypted;

    @Builder.Default
    private boolean enabled = true;

    @Builder.Default
    private int failThreshold = 1;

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
