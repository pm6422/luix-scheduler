package engine

import (
	"errors"
	"fmt"
	"strconv"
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

// ParseZone parses an IANA timezone name, defaulting to UTC when blank.
func ParseZone(timezone string) (*time.Location, error) {
	if strings.TrimSpace(timezone) == "" {
		return time.UTC, nil
	}
	return tz.ParseValidZone(timezone)
}

// ParseCron parses a 6-field cron expression (sec min hour day month weekday) or a descriptor such
// as @daily. When both day and weekday are restricted, both must match. The day field also accepts
// L for the last day of the month, and weekday 7 is Sunday.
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
		return nil, fmt.Errorf("Cron must have 6 fields (sec min hour day month weekday), got %d", len(fields))
	}
	for i := range fields {
		if fields[i] == "?" {
			fields[i] = "*"
		}
	}
	lastDay := strings.EqualFold(fields[3], "L")
	if lastDay {
		fields[3] = "28-31"
	}
	fields[5] = sundayAsZero(fields[5])
	restricted := fields[3] != "*" && fields[5] != "*"

	parsed, err := cronParser.Parse(strings.Join(fields, " "))
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression %q: %w", trimmed, err)
	}
	if !restricted && !lastDay {
		return parsed, nil
	}
	spec, ok := parsed.(*cron.SpecSchedule)
	if !ok {
		return parsed, nil
	}
	// robfig/cron runs when either the day or the weekday matches. Let it match the day only
	// and check the rest here.
	filtered := &dayFilter{weekdays: spec.Dow, lastDay: lastDay}
	spec.Dow = everyWeekday
	filtered.days = spec
	return filtered, nil
}

// everyWeekday sets all weekdays plus robfig/cron's marker for an unrestricted field.
const everyWeekday = 1<<63 | 1<<7 - 1

// dayFilter keeps the runs of days that fall on one of weekdays and, with lastDay, on the last
// day of the month.
type dayFilter struct {
	days     *cron.SpecSchedule
	weekdays uint64
	lastDay  bool
}

func (f *dayFilter) Next(t time.Time) time.Time {
	limit := t.AddDate(100, 0, 0)
	for {
		t = f.days.Next(t)
		if t.IsZero() || t.After(limit) {
			return time.Time{}
		}
		if f.weekdays&(1<<uint(t.Weekday())) != 0 && (!f.lastDay || t.AddDate(0, 0, 1).Day() == 1) {
			return t
		}
		// Skip the rest of this day.
		t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location()).Add(-time.Second)
	}
}

// sundayAsZero rewrites weekday 7 to robfig/cron's 0, also at the end of a range such as 5-7 or FRI-SUN.
func sundayAsZero(field string) string {
	parts := strings.Split(field, ",")
	for i, part := range parts {
		days, step, stepped := strings.Cut(part, "/")
		from, to, isRange := strings.Cut(days, "-")
		switch {
		case !isRange && !stepped && days == "7":
			parts[i] = "0"
		case isRange && !stepped && from == "7":
			parts[i] = "0-" + to
		case isRange && (to == "7" || strings.EqualFold(to, "SUN")) && from != "0" && !strings.EqualFold(from, "SUN"):
			first := weekdayNumber(from)
			every := 1
			if stepped {
				every, _ = strconv.Atoi(step)
			}
			if first < 1 || every < 1 {
				continue // robfig/cron reports the error
			}
			list := make([]string, 0, 7)
			for d := first; d <= 7; d += every {
				list = append(list, strconv.Itoa(d%7))
			}
			parts[i] = strings.Join(list, ",")
		}
	}
	return strings.Join(parts, ",")
}

// weekdayNumber returns 1 (Monday) to 6 (Saturday), or 0 if day is something else.
func weekdayNumber(day string) int {
	for i, name := range []string{"MON", "TUE", "WED", "THU", "FRI", "SAT"} {
		if strings.EqualFold(day, name) || day == strconv.Itoa(i+1) {
			return i + 1
		}
	}
	return 0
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
