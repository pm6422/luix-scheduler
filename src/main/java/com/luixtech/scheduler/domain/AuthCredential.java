package com.luixtech.scheduler.domain;

import com.luixtech.scheduler.domain.enums.AuthType;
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
public class AuthCredential {

    private String id;

    private String name;

    private AuthType authType;

    private String configEncrypted;

    private String description;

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
