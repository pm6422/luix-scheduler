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

	// 5-field cron must be rejected (Spring 6-field requirement).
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
