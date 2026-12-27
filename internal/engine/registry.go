package engine

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-scheduler/internal/db"
)

// Registry manages active scheduled timers for all enabled jobs with instant hot-reload on edits.
type Registry struct {
	queries     *db.Queries
	runner      *Runner
	lockManager *LockManager

	scheduleMu sync.Mutex // one Reschedule at a time, so the latest saved job always wins

	mu     sync.Mutex
	timers map[string]*jobTimer
}

type jobTimer struct{ cancel context.CancelFunc }

func NewRegistry(queries *db.Queries, runner *Runner, lockManager *LockManager) *Registry {
	return &Registry{
		queries:     queries,
		runner:      runner,
		lockManager: lockManager,
		timers:      make(map[string]*jobTimer),
	}
}

// Start loads all enabled jobs from PostgreSQL and schedules them.
func (r *Registry) Start(ctx context.Context) error {
	jobs, err := r.queries.ListEnabledJobs(ctx)
	if err != nil {
		return err
	}
	slog.Info("Loading enabled jobs into the scheduler registry...", "count", len(jobs))
	for _, job := range jobs {
		if err := r.Reschedule(ctx, job.ID); err != nil {
			slog.Error("Failed to schedule job.", "job", job.Name, "id", job.ID, "err", err)
		}
	}
	return nil
}

// Reschedule replaces the job's timer to match its saved definition and stores its nextRunAt.
// The timer is removed if the job is disabled or no longer exists.
func (r *Registry) Reschedule(ctx context.Context, jobID string) error {
	ctx = context.WithoutCancel(ctx)
	r.scheduleMu.Lock()
	defer r.scheduleMu.Unlock()

	job, err := db.Retry(ctx, func() (db.JobDefinition, error) { return r.queries.GetJobByID(ctx, jobID) })
	if errors.Is(err, pgx.ErrNoRows) {
		r.cancel(jobID)
		return nil
	}
	if err != nil {
		return err
	}
	r.cancel(jobID)

	if !job.Enabled {
		// A disabled ONCE job keeps its target time, so it can be enabled again.
		if job.ScheduleType != "ONCE" && job.NextRunAt != nil {
			return r.saveSchedule(ctx, jobID, false, nil)
		}
		return nil
	}

	now := time.Now().UTC()
	nextRun, err := ComputeNextRunAt(job, now)
	if err != nil {
		return err
	}
	if nextRun == nil || (job.ScheduleType == "ONCE" && nextRun.Before(now)) {
		if job.ScheduleType == "ONCE" {
			slog.Warn("ONCE job target time is in the past; disabling.", "job", job.Name, "target", nextRun)
			return r.saveSchedule(ctx, jobID, false, nil)
		}
		slog.Warn("Job has no upcoming run.", "job", job.Name, "id", jobID)
		return r.saveSchedule(ctx, jobID, true, nil)
	}
	if err := r.saveSchedule(ctx, jobID, true, nextRun); err != nil {
		slog.Error("Failed to save nextRunAt.", "job", job.Name, "err", err)
	}

	schedCtx, cancel := context.WithCancel(context.Background())
	timer := &jobTimer{cancel: cancel}
	r.mu.Lock()
	r.timers[jobID] = timer
	r.mu.Unlock()

	go func() {
		defer r.removeTimer(jobID, timer)
		r.runLoop(schedCtx, job, *nextRun)
	}()
	slog.Info("Scheduled job.", "job", job.Name, "id", jobID, "type", job.ScheduleType, "nextRunAt", nextRun.Format(time.RFC3339))
	return nil
}

func (r *Registry) runLoop(ctx context.Context, job db.JobDefinition, next time.Time) {
	for {
		timer := time.NewTimer(max(0, time.Until(next)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		r.runner.TriggerAsync(job.ID, "SCHEDULED")

		if job.ScheduleType == "ONCE" {
			r.advanceSchedule(job, next, nil)
			return
		}
		computed, err := ComputeNextRunAt(job, time.Now().UTC())
		if err != nil || computed == nil {
			slog.Error("Stopping schedule loop: could not compute next run.", "job", job.Name, "err", err)
			r.advanceSchedule(job, next, nil)
			return
		}
		r.advanceSchedule(job, next, computed)
		next = *computed
	}
}

// advanceSchedule stores the run after firedAt. A ONCE job has none and is disabled.
func (r *Registry) advanceSchedule(job db.JobDefinition, firedAt time.Time, next *time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if now := time.Now().UTC(); now.After(firedAt) {
		firedAt = now
	}
	_, err := db.Retry(ctx, func() (struct{}, error) {
		return struct{}{}, r.queries.AdvanceJobSchedule(ctx, db.AdvanceJobScheduleParams{
			ID:        job.ID,
			Enabled:   job.ScheduleType != "ONCE",
			NextRunAt: next,
			FiredAt:   firedAt,
		})
	})
	if err != nil {
		slog.Error("Failed to save nextRunAt.", "job", job.Name, "err", err)
	}
}

func (r *Registry) saveSchedule(ctx context.Context, jobID string, enabled bool, next *time.Time) error {
	return r.queries.SetJobSchedule(ctx, db.SetJobScheduleParams{ID: jobID, Enabled: enabled, NextRunAt: next})
}

func (r *Registry) cancel(jobID string) {
	r.mu.Lock()
	timer, ok := r.timers[jobID]
	delete(r.timers, jobID)
	r.mu.Unlock()
	if ok {
		timer.cancel()
		slog.Info("Cancelled scheduled job.", "jobId", jobID)
	}
}

// removeTimer forgets a finished timer unless a newer one has replaced it.
func (r *Registry) removeTimer(jobID string, timer *jobTimer) {
	timer.cancel()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.timers[jobID] == timer {
		delete(r.timers, jobID)
	}
}

func (r *Registry) Stop() {
	r.mu.Lock()
	for id, timer := range r.timers {
		timer.cancel()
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
