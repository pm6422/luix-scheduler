package engine

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pm6422/luix-go/tz"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/robfig/cron/v3"
)

const previewFormat = "2006-01-02 15:04:05"

var cronParser = cron.NewParser(
	cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)

// ParseZone parses an IANA timezone name, defaulting to time.Local when blank.
func ParseZone(timezone string) (*time.Location, error) {
	if strings.TrimSpace(timezone) == "" {
		return time.UTC, nil
	}
	return tz.ParseValidZone(timezone)
}

// ParseCron parses a Spring 6-field cron expression (sec min hour dom month dow) with optional `?` wildcard.
func ParseCron(expr string) (cron.Schedule, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return nil, errors.New("Cron expression is required")
	}
	if strings.HasPrefix(trimmed, "@") {
		return cronParser.Parse(trimmed)
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 6 {
		return nil, fmt.Errorf("Spring Cron must have 6 fields (sec min hour day month weekday), got %d", len(fields))
	}
	// Normalize Quartz/Spring '?' to '*' for robfig/cron compatibility.
	for i := range fields {
		if fields[i] == "?" {
			fields[i] = "*"
		}
	}
	sched, err := cronParser.Parse(strings.Join(fields, " "))
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression %q: %w", trimmed, err)
	}
	return sched, nil
}

// PreviewNextRuns returns up to count upcoming trigger times formatted as "YYYY-MM-DD HH:mm:ss" in timezone.
func PreviewNextRuns(cronExpr, timezone string, count int) ([]string, error) {
	sched, err := ParseCron(cronExpr)
	if err != nil {
		return nil, err
	}
	loc, err := ParseZone(timezone)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		count = 5
	}
	results := make([]string, 0, count)
	cursor := time.Now().In(loc)
	for i := 0; i < count; i++ {
		next := sched.Next(cursor)
		if next.IsZero() {
			break
		}
		results = append(results, next.In(loc).Format(previewFormat))
		cursor = next
	}
	return results, nil
}

// ComputeNextRunAt computes the next UTC run time for job starting from base.
func ComputeNextRunAt(job db.JobDefinition, base time.Time) (*time.Time, error) {
	if !job.Enabled || job.ScheduleType == "" {
		return nil, nil
	}
	if base.IsZero() {
		base = time.Now().UTC()
	}
	switch job.ScheduleType {
	case "CRON":
		sched, err := ParseCron(job.CronExpr.String)
		if err != nil {
			return nil, err
		}
		loc, err := ParseZone(job.Timezone)
		if err != nil {
			return nil, err
		}
		next := sched.Next(base.In(loc))
		if next.IsZero() {
			return nil, nil
		}
		utc := next.UTC()
		return &utc, nil
	case "FIXED_RATE":
		if job.IntervalSec == nil || *job.IntervalSec <= 0 {
			return nil, errors.New("interval seconds must be > 0 for FIXED_RATE")
		}
		next := base.Add(time.Duration(*job.IntervalSec) * time.Second).UTC()
		return &next, nil
	case "ONCE":
		return job.NextRunAt, nil
	default:
		return nil, fmt.Errorf("unsupported schedule type: %s", job.ScheduleType)
	}
}

// ValidateSchedule validates scheduleType, cronExpr, intervalSec, and timezone.
func ValidateSchedule(scheduleType, cronExpr string, intervalSec *int32, timezone string) error {
	if _, err := ParseZone(timezone); err != nil {
		return err
	}
	switch scheduleType {
	case "CRON":
		_, err := ParseCron(cronExpr)
		return err
	case "FIXED_RATE":
		if intervalSec == nil || *intervalSec < 1 {
			return errors.New("Interval must be at least 1 second")
		}
		return nil
	case "ONCE":
		return nil
	default:
		return fmt.Errorf("unsupported schedule type: %s", scheduleType)
	}
}
