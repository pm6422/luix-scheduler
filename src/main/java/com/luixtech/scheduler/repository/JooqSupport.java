package com.luixtech.scheduler.repository;

import com.luixtech.boot.jooq.JooqTypeSupport;

import java.time.Instant;
import java.time.OffsetDateTime;

final class JooqSupport {

    private JooqSupport() {
    }

    static OffsetDateTime toOffsetDateTime(Instant instant) {
        return JooqTypeSupport.toOffsetDateTime(instant);
    }

    static Instant toInstant(OffsetDateTime odt) {
        return JooqTypeSupport.toInstant(odt);
    }
}
