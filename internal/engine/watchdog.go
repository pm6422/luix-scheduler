package engine

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/model"
)

// WatchdogStore abstracts DB reads/writes used by AsyncTimeoutWatchdog for testability.
type WatchdogStore interface {
	ListPendingAsync(ctx context.Context) ([]db.JobExecution, error)
	GetJobByID(ctx context.Context, id string) (db.JobDefinition, error)
	SaveExecution(ctx context.Context, p db.UpsertExecutionParams) (db.JobExecution, error)
	SaveJob(ctx context.Context, p db.UpsertJobParams) (db.JobDefinition, error)
}

type sqlWatchdogStore struct{ q *db.Queries }

func NewSQLWatchdogStore(q *db.Queries) WatchdogStore { return &sqlWatchdogStore{q: q} }
func (s *sqlWatchdogStore) ListPendingAsync(ctx context.Context) ([]db.JobExecution, error) {
	return s.q.ListPendingAsyncExecutions(ctx)
}
func (s *sqlWatchdogStore) GetJobByID(ctx context.Context, id string) (db.JobDefinition, error) {
	return s.q.GetJobByID(ctx, id)
}
func (s *sqlWatchdogStore) SaveExecution(ctx context.Context, p db.UpsertExecutionParams) (db.JobExecution, error) {
	return s.q.UpsertExecution(ctx, p)
}
func (s *sqlWatchdogStore) SaveJob(ctx context.Context, p db.UpsertJobParams) (db.JobDefinition, error) {
	return s.q.UpsertJob(ctx, p)
}

// AsyncTimeoutWatchdog marks overdue RUNNING ASYNC_CALLBACK executions as TIMEOUT.
type AsyncTimeoutWatchdog struct {
	store             WatchdogStore
	lockManager       *LockManager
	alertDispatcher   *alert.Dispatcher
	defaultTimeoutSec int
}

func NewAsyncTimeoutWatchdog(store WatchdogStore, lockManager *LockManager, dispatcher *alert.Dispatcher, defaultTimeoutSec int) *AsyncTimeoutWatchdog {
	if defaultTimeoutSec <= 0 {
		defaultTimeoutSec = 30
	}
	return &AsyncTimeoutWatchdog{
		store:             store,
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
		_, _ = w.ScanOnce(ctx)

		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = w.ScanOnce(ctx)
			}
		}
	}()
}

// ScanOnce checks pending async callback executions and times out overdue entries.
func (w *AsyncTimeoutWatchdog) ScanOnce(ctx context.Context) (int, error) {
	pending, err := w.store.ListPendingAsync(ctx)
	if err != nil || len(pending) == 0 {
		return 0, err
	}
	now := time.Now().UTC()
	timedOut := 0
	for _, exec := range pending {
		job, jobErr := w.store.GetJobByID(ctx, exec.JobID)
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
		savedExec, err := w.store.SaveExecution(ctx, db.UpsertExecutionParams{
			ID:                exec.ID,
			JobID:             exec.JobID,
			TriggerType:       exec.TriggerType,
			Status:            "TIMEOUT",
			Attempt:           exec.Attempt,
			HttpStatus:        exec.HttpStatus,
			ResponseSnippet:   exec.ResponseSnippet,
			ErrorMessage:      &errMsg,
			CallbackTokenHash: model.PgText(""),
			StartedAt:         exec.StartedAt,
			FinishedAt:        &now,
			DurationMs:        &dur,
		})
		if err != nil {
			continue
		}

		if jobErr == nil {
			job.ConsecutiveFailures++
			savedJob, saveErr := w.store.SaveJob(ctx, db.UpsertJobParams{
				ID:                  job.ID,
				ProjectGroup:        job.ProjectGroup,
				Name:                job.Name,
				Enabled:             job.Enabled,
				ScheduleType:        job.ScheduleType,
				CronExpr:            job.CronExpr,
				IntervalSec:         job.IntervalSec,
				Timezone:            job.Timezone,
				ExecutorType:        job.ExecutorType,
				TargetConfig:        job.TargetConfig,
				CredentialID:        job.CredentialID,
				ExecutionMode:       job.ExecutionMode,
				TimeoutSec:          job.TimeoutSec,
				MaxRetries:          job.MaxRetries,
				RetryBackoffSec:     job.RetryBackoffSec,
				ConcurrencyPolicy:   job.ConcurrencyPolicy,
				ConsecutiveFailures: job.ConsecutiveFailures,
				LastRunAt:           job.LastRunAt,
				NextRunAt:           job.NextRunAt,
				CreatedAt:           job.CreatedAt,
				UpdatedAt:           now,
			})
			if saveErr == nil && w.alertDispatcher != nil {
				w.alertDispatcher.NotifyFailureAsync(savedJob, savedExec, int(savedJob.ConsecutiveFailures))
			}
		}

		w.lockManager.Release(exec.JobID, exec.ID)
		timedOut++
		slog.Warn("async job execution timed out", "runId", exec.ID, "jobId", exec.JobID, "timeoutSec", timeoutSec)
	}
	return timedOut, nil
}
