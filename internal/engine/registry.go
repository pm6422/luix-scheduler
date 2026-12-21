package engine

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/pm6422/luix-scheduler/internal/db"
)

// Registry manages active scheduled timers for all enabled jobs with instant hot-reload on edits.
type Registry struct {
	queries     *db.Queries
	runner      *Runner
	lockManager *LockManager

	mu     sync.Mutex
	timers map[string]context.CancelFunc
}

func NewRegistry(queries *db.Queries, runner *Runner, lockManager *LockManager) *Registry {
	return &Registry{
		queries:     queries,
		runner:      runner,
		lockManager: lockManager,
		timers:      make(map[string]context.CancelFunc),
	}
}

// Start loads all enabled jobs from PostgreSQL and schedules them.
func (r *Registry) Start(ctx context.Context) error {
	jobs, err := r.queries.ListEnabledJobs(ctx)
	if err != nil {
		return err
	}
	slog.Info("loading enabled jobs into scheduler registry", "count", len(jobs))
	for _, job := range jobs {
		if err := r.ScheduleOrReschedule(ctx, job); err != nil {
			slog.Error("failed to schedule job", "job", job.Name, "id", job.ID, "err", err)
		}
	}
	return nil
}

// ScheduleOrReschedule replaces any active timer for job and persists its nextRunAt.
func (r *Registry) ScheduleOrReschedule(ctx context.Context, job db.JobDefinition) error {
	r.Cancel(job.ID)

	if !job.Enabled {
		if job.NextRunAt != nil {
			job.NextRunAt = nil
			_ = r.saveJobScheduleState(ctx, job)
		}
		return nil
	}

	now := time.Now().UTC()
	nextRun, err := ComputeNextRunAt(job, now)
	if err != nil {
		return err
	}

	if job.ScheduleType == "ONCE" {
		if nextRun == nil {
			t := now.Add(5 * time.Second)
			nextRun = &t
		}
		if nextRun.Before(now) {
			slog.Info("ONCE job target time is in the past; disabling", "job", job.Name, "target", nextRun)
			job.Enabled = false
			job.NextRunAt = nil
			return r.saveJobScheduleState(ctx, job)
		}
	}

	if nextRun == nil {
		return nil
	}

	job.NextRunAt = nextRun
	_ = r.saveJobScheduleState(ctx, job)

	schedCtx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.timers[job.ID] = cancel
	r.mu.Unlock()

	go r.runLoop(schedCtx, job, *nextRun)
	slog.Info("scheduled job", "job", job.Name, "id", job.ID, "type", job.ScheduleType, "nextRunAt", nextRun.Format(time.RFC3339))
	return nil
}

func (r *Registry) runLoop(ctx context.Context, job db.JobDefinition, firstRun time.Time) {
	next := firstRun
	for {
		wait := time.Until(next)
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		r.runner.TriggerAsync(job.ID, "SCHEDULED")

		if job.ScheduleType == "ONCE" {
			r.mu.Lock()
			delete(r.timers, job.ID)
			r.mu.Unlock()
			return
		}

		computed, err := ComputeNextRunAt(job, time.Now().UTC())
		if err != nil || computed == nil {
			slog.Error("stopping schedule loop: could not compute next run", "job", job.Name, "err", err)
			return
		}
		next = *computed
	}
}

func (r *Registry) Cancel(jobID string) {
	r.mu.Lock()
	cancel, ok := r.timers[jobID]
	if ok {
		delete(r.timers, jobID)
	}
	r.mu.Unlock()
	if ok {
		cancel()
		slog.Info("cancelled scheduled job", "jobId", jobID)
	}
}

func (r *Registry) Stop() {
	r.mu.Lock()
	for id, cancel := range r.timers {
		cancel()
		delete(r.timers, id)
	}
	r.mu.Unlock()
}

func (r *Registry) TriggerNow(jobID string) string {
	return r.runner.TriggerAsync(jobID, "MANUAL")
}

func (r *Registry) IsScheduled(jobID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.timers[jobID]
	return ok
}

func (r *Registry) IsRunning(jobID string) bool {
	return r.lockManager.IsRunning(jobID)
}

func (r *Registry) RunningCount() int {
	return r.lockManager.ActiveCount()
}

func (r *Registry) saveJobScheduleState(ctx context.Context, job db.JobDefinition) error {
	_, err := r.queries.UpsertJob(ctx, db.UpsertJobParams{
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
		UpdatedAt:           time.Now().UTC(),
	})
	return err
}
