package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import org.junit.jupiter.api.Test;

import java.time.Instant;
import java.time.ZonedDateTime;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class CronScheduleHelperTest {

    @Test
    void previewsNextFiveRunsInTimezone() {
        List<ZonedDateTime> runs = CronScheduleHelper.previewNextRuns("0 0 17 * * MON-FRI", "America/New_York", 5);
        assertThat(runs).hasSize(5);
        assertThat(runs).allSatisfy(dt -> {
            assertThat(dt.getZone().getId()).isEqualTo("America/New_York");
            assertThat(dt.getHour()).isEqualTo(17);
            assertThat(dt.getMinute()).isEqualTo(0);
        });
    }

    @Test
    void rejectsInvalidCronExpression() {
        assertThatThrownBy(() -> CronScheduleHelper.validateSchedule(ScheduleType.CRON, "invalid cron", null, "UTC"))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void computesNextRunForFixedRate() {
        Instant now = Instant.parse("2026-11-22T09:00:00Z");
        JobDefinition job = JobDefinition.builder()
                .enabled(true)
                .scheduleType(ScheduleType.FIXED_RATE)
                .intervalSec(120)
                .timezone("UTC")
                .build();

        assertThat(CronScheduleHelper.computeNextRunAt(job, now))
                .isEqualTo(Instant.parse("2026-11-22T09:02:00Z"));
    }
}
