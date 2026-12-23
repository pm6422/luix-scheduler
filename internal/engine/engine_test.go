package engine

import (
	"testing"
	"time"

	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/model"
)

func TestCronParsePreviewAndTimezone(t *testing.T) {
	runs, err := PreviewNextRuns("0 0/5 * * * *", "Asia/Shanghai", 5)
	if err != nil {
		t.Fatalf("PreviewNextRuns: %v", err)
	}
	if len(runs) != 5 {
		t.Fatalf("expected 5 preview runs, got %d", len(runs))
	}

	// Quartz-style '?' wildcard should be normalized cleanly.
	if _, err := ParseCron("0 0 17 ? * MON-FRI"); err != nil {
		t.Fatalf("ParseCron with ?: %v", err)
	}

	// 5-field cron must be rejected (seconds are required).
	if _, err := ParseCron("*/5 * * * *"); err == nil {
		t.Fatal("expected error for 5-field cron")
	}

	base := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	next, err := ComputeNextRunAt(db.JobDefinition{
		Enabled:      true,
		ScheduleType: "CRON",
		CronExpr:     model.PgText("0 0 12 * * *"),
		Timezone:     "UTC",
	}, base)
	if err != nil || next == nil {
		t.Fatalf("ComputeNextRunAt: %v", err)
	}
	want := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %v, want %v", next, want)
	}

	interval := int32(60)
	nextFixed, err := ComputeNextRunAt(db.JobDefinition{
		Enabled:      true,
		ScheduleType: "FIXED_RATE",
		IntervalSec:  &interval,
		Timezone:     "UTC",
	}, base)
	if err != nil || nextFixed == nil || !nextFixed.Equal(base.Add(60*time.Second)) {
		t.Fatalf("unexpected FIXED_RATE next: %v err=%v", nextFixed, err)
	}
}

func TestCallbackToken(t *testing.T) {
	tok := GenerateCallbackToken()
	hash := HashCallbackToken(tok)
	if !MatchCallbackToken(tok, hash) {
		t.Fatal("expected valid token match")
	}
	if MatchCallbackToken("wrong", hash) {
		t.Fatal("expected wrong token mismatch")
	}
	if MatchCallbackToken("", hash) {
		t.Fatal("expected blank token mismatch")
	}
}

func TestCronDayRules(t *testing.T) {
	base := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) // Wednesday
	for expr, want := range map[string][]string{
		"0 0 9 1-7 * MON":   {"2027-01-04", "2027-02-01", "2027-03-01"}, // first Monday of the month
		"* * * 13 * FRI":    {"2027-08-13", "2027-08-13", "2027-08-13"},
		"0 0 9 L * *":       {"2026-12-31", "2027-01-31", "2027-02-28"},
		"0 0 9 L * SUN":     {"2027-01-31", "2027-02-28", "2027-10-31"},
		"0 0 9 * * 7":       {"2026-12-27", "2027-01-03", "2027-01-10"},
		"0 0 9 ? * 5-7":     {"2026-12-25", "2026-12-26", "2026-12-27"},
		"0 0 9 * * FRI-SUN": {"2026-12-25", "2026-12-26", "2026-12-27"},
		"0 0 9 * * MON,SUN": {"2026-12-27", "2026-12-28", "2027-01-03"},
		"0 0 9 * * MON-FRI": {"2026-12-24", "2026-12-25", "2026-12-28"},
		"0 0 9 15 * *":      {"2027-01-15", "2027-02-15", "2027-03-15"},
		"0 0 9 30 2 MON":    {},
		"0 0 9 29 2 MON":    {"2044-02-29", "2072-02-29"},
		"0 0 9 * * 1-7/2":   {"2026-12-25", "2026-12-27", "2026-12-28"},
	} {
		sched, err := ParseCron(expr)
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		at := base
		for i := 0; i < max(1, len(want)); i++ {
			at = sched.Next(at)
			if len(want) == 0 {
				if !at.IsZero() {
					t.Errorf("%s: got %s, want no run", expr, at)
				}
				break
			}
			if got := at.Format(time.DateOnly); got != want[i] {
				t.Errorf("%s: run %d = %s, want %s", expr, i+1, got, want[i])
			}
		}
	}
	for _, expr := range []string{"0 0 9 * * 8", "0 0 9 * * FOO-SUN", "0 0 9 * * 1-7/x", "0 0 9 15W * *"} {
		if _, err := ParseCron(expr); err == nil {
			t.Errorf("%s: expected an error", expr)
		}
	}
}

func TestValidateSchedule(t *testing.T) {
	sec := func(n int32) *int32 { return &n }
	for _, c := range []struct {
		kind, cron, zone string
		interval         *int32
		ok               bool
	}{
		{"CRON", "0 0 9 * * *", "UTC", nil, true},
		{"CRON", "", "UTC", nil, false},
		{"CRON", "0 0 9 * * *", "Mars/Base", nil, false},
		{"FIXED_RATE", "", "Asia/Shanghai", sec(1), true},
		{"FIXED_RATE", "", "UTC", sec(0), false},
		{"FIXED_RATE", "", "UTC", nil, false},
		{"ONCE", "", "UTC", nil, true},
		{"cron", "0 0 9 * * *", "UTC", nil, false},
	} {
		if err := ValidateSchedule(c.kind, c.cron, c.interval, c.zone); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestLockManager(t *testing.T) {
	m := NewLockManager()
	if !m.TryAcquire("job", "r1") || m.TryAcquire("job", "r2") || !m.TryAcquire("other", "r3") || m.ActiveCount() != 2 {
		t.Fatal("a job must have one owner")
	}
	m.Release("job", "r2") // not the owner
	m.ReplaceOwner("job", "r2", "r9")
	if !m.IsRunning("job") {
		t.Fatal("a stranger released the lock")
	}
	m.ReplaceOwner("job", "r1", "r2")
	m.Release("job", "r1")
	if !m.IsRunning("job") {
		t.Fatal("the former owner released the lock")
	}
	m.Release("job", "r2")
	if m.IsRunning("job") {
		t.Fatal("the owner could not release the lock")
	}
}
