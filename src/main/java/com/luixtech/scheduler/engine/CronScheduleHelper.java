package com.luixtech.scheduler.engine;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import org.springframework.scheduling.support.CronExpression;

import java.time.Instant;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.util.ArrayList;
import java.util.List;

/**
 * Validates Spring 6-field Cron expressions and calculates next trigger times
 * with IANA timezones.
 */
public final class CronScheduleHelper {

    private CronScheduleHelper() {
    }

    public static String defaultTimezoneId() {
        return ZoneId.systemDefault().getId();
    }

    public static ZoneId parseZone(String timezone) {
        if (timezone == null || timezone.isBlank()) {
            return ZoneId.systemDefault();
        }
        return ZoneId.of(timezone.trim());
    }

    public static CronExpression parseCron(String cronExpr) {
        if (cronExpr == null || cronExpr.isBlank()) {
            throw new IllegalArgumentException("Cron expression is required");
        }
        return CronExpression.parse(cronExpr.trim());
    }

    public static List<ZonedDateTime> previewNextRuns(String cronExpr, String timezone, int count) {
        CronExpression cron = parseCron(cronExpr);
        ZoneId zoneId = parseZone(timezone);
        List<ZonedDateTime> results = new ArrayList<>();
        ZonedDateTime cursor = ZonedDateTime.now(zoneId);
        for (int i = 0; i < count; i++) {
            cursor = cron.next(cursor);
            if (cursor == null) {
                break;
            }
            results.add(cursor);
        }
        return results;
    }

    public static Instant computeNextRunAt(JobDefinition job, Instant from) {
        if (job == null || !job.isEnabled() || job.getScheduleType() == null) {
            return null;
        }
        Instant base = from != null ? from : Instant.now();
        return switch (job.getScheduleType()) {
            case CRON -> {
                CronExpression cron = parseCron(job.getCronExpr());
                ZoneId zone = parseZone(job.getTimezone());
                ZonedDateTime next = cron.next(base.atZone(zone));
                yield next != null ? next.toInstant() : null;
            }
            case FIXED_RATE -> {
                Integer interval = job.getIntervalSec();
                if (interval == null || interval <= 0) {
                    throw new IllegalArgumentException("Interval seconds must be > 0 for FIXED_RATE");
                }
                yield base.plusSeconds(interval);
            }
            case ONCE -> job.getNextRunAt();
        };
    }

    public static void validateSchedule(ScheduleType scheduleType, String cronExpr, Integer intervalSec,
            String timezone) {
        parseZone(timezone);
        if (scheduleType == null) {
            throw new IllegalArgumentException("Schedule type is required");
        }
        switch (scheduleType) {
            case CRON -> parseCron(cronExpr);
            case FIXED_RATE -> {
                if (intervalSec == null || intervalSec < 1) {
                    throw new IllegalArgumentException("Interval seconds must be >= 1");
                }
            }
            case ONCE -> {
                // nextRunAt validated at service layer or defaults to immediate
            }
        }
    }
}
