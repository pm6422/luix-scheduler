package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/db"
)

// AsyncTimeoutWatchdog marks overdue RUNNING ASYNC_CALLBACK executions as TIMEOUT.
type AsyncTimeoutWatchdog struct {
	queries           *db.Queries
	lockManager       *LockManager
	alertDispatcher   *alert.Dispatcher
	defaultTimeoutSec int
}

func NewAsyncTimeoutWatchdog(queries *db.Queries, lockManager *LockManager, dispatcher *alert.Dispatcher, defaultTimeoutSec int) *AsyncTimeoutWatchdog {
	if defaultTimeoutSec <= 0 {
		defaultTimeoutSec = 30
	}
	return &AsyncTimeoutWatchdog{
		queries:           queries,
		lockManager:       lockManager,
		alertDispatcher:   dispatcher,
		defaultTimeoutSec: defaultTimeoutSec,
	}
}

// Start runs the watchdog scan loop until ctx is cancelled.
func (w *AsyncTimeoutWatchdog) Start(ctx context.Context) {
	go func() {
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		w.scan(ctx)

		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.scan(ctx)
			}
		}
	}()
}

func (w *AsyncTimeoutWatchdog) scan(ctx context.Context) {
	if _, err := w.ScanOnce(ctx); err != nil && ctx.Err() == nil {
		slog.Error("Failed to scan for overdue async executions.", "err", err)
	}
}

// ScanOnce checks pending async callback executions and times out overdue entries.
func (w *AsyncTimeoutWatchdog) ScanOnce(ctx context.Context) (int, error) {
	pending, err := w.queries.ListPendingAsyncExecutions(ctx)
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	now := time.Now().UTC()
	timedOut := 0
	for _, exec := range pending {
		job, jobErr := w.queries.GetJobByID(ctx, exec.JobID)
		timeoutSec := w.defaultTimeoutSec
		if jobErr == nil && job.TimeoutSec > 0 {
			timeoutSec = int(job.TimeoutSec)
		}
		deadline := exec.StartedAt.Add(time.Duration(timeoutSec) * time.Second)
		if !now.After(deadline) {
			continue
		}

		dur := now.Sub(exec.StartedAt).Milliseconds()
		errMsg := fmt.Sprintf("Async callback timed out: no callback received within %ds", timeoutSec)
		savedExec, err := FinishExecution(ctx, w.queries, db.FinishExecutionParams{
			ID:           exec.ID,
			Status:       "TIMEOUT",
			ErrorMessage: &errMsg,
			FinishedAt:   now,
			DurationMs:   dur,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue // its callback arrived in the meantime
		}
		if err != nil {
			slog.Error("Failed to time out async execution.", "runId", exec.ID, "jobId", exec.JobID, "err", err)
			continue
		}
		RecordOutcome(ctx, w.queries, w.alertDispatcher, savedExec)

		w.lockManager.Release(exec.JobID, exec.ID)
		timedOut++
		slog.Warn("Async job execution timed out.", "runId", exec.ID, "jobId", exec.JobID, "timeoutSec", timeoutSec)
	}
	return timedOut, nil
}
