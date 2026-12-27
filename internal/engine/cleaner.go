package engine

import (
	"context"
	"log/slog"
	"time"

	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/robfig/cron/v3"
)

// RetentionCleaner periodically purges expired job_execution history (daily at 03:30).
type RetentionCleaner struct {
	queries       *db.Queries
	retentionDays int
	c             *cron.Cron
}

func NewRetentionCleaner(queries *db.Queries, retentionDays int) *RetentionCleaner {
	return &RetentionCleaner{
		queries:       queries,
		retentionDays: retentionDays,
	}
}

func (rc *RetentionCleaner) Start() {
	if rc.retentionDays <= 0 {
		return
	}
	rc.c = cron.New(cron.WithSeconds())
	_, _ = rc.c.AddFunc("0 30 3 * * *", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = rc.PurgeOnce(ctx)
	})
	rc.c.Start()
}

func (rc *RetentionCleaner) Stop() {
	if rc.c != nil {
		rc.c.Stop()
	}
}

func (rc *RetentionCleaner) PurgeOnce(ctx context.Context) (int64, error) {
	if rc.retentionDays <= 0 {
		return 0, nil
	}
	cutoff := time.Now().UTC().Add(-time.Duration(rc.retentionDays) * 24 * time.Hour)
	deleted, err := rc.queries.DeleteExecutionsOlderThanExcludingStatus(ctx, db.DeleteExecutionsOlderThanExcludingStatusParams{
		StartedAt: cutoff,
		Status:    "RUNNING",
	})
	if err != nil {
		slog.Error("Failed to purge expired executions.", "err", err)
		return 0, err
	}
	if deleted > 0 {
		slog.Info("Purged expired job_execution records.", "deleted", deleted, "retentionDays", rc.retentionDays)
	}
	return deleted, nil
}
