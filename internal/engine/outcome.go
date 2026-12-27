package engine

import (
	"context"
	"log/slog"
	"strings"

	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/db"
)

// FinishExecution saves the final state of a RUNNING execution. It returns pgx.ErrNoRows when
// the execution was already finished by someone else.
func FinishExecution(ctx context.Context, q *db.Queries, p db.FinishExecutionParams) (db.JobExecution, error) {
	p.ResponseSnippet = cleanText(p.ResponseSnippet)
	p.ErrorMessage = cleanText(p.ErrorMessage)
	return db.Retry(ctx, func() (db.JobExecution, error) { return q.FinishExecution(ctx, p) })
}

// RecordOutcome updates the job's failure streak for a finished run and sends the matching alert.
func RecordOutcome(ctx context.Context, q *db.Queries, dispatcher *alert.Dispatcher, exec db.JobExecution) {
	succeeded := exec.Status == "SUCCEEDED"
	job, err := db.Retry(ctx, func() (db.JobDefinition, error) { return q.GetJobByID(ctx, exec.JobID) })
	if err != nil {
		slog.Error("Failed to load job for its run result; no alert sent.", "jobId", exec.JobID, "runId", exec.ID, "err", err)
		return
	}
	streak, err := db.Retry(ctx, func() (db.RecordJobOutcomeRow, error) {
		return q.RecordJobOutcome(ctx, db.RecordJobOutcomeParams{ID: exec.JobID, Succeeded: succeeded})
	})
	if err != nil {
		// Still alert, based on the last known streak.
		slog.Error("Failed to update the job's failure streak.", "jobId", exec.JobID, "runId", exec.ID, "err", err)
		streak.PreviousFailures = job.ConsecutiveFailures
		streak.ConsecutiveFailures = job.ConsecutiveFailures + 1
	}
	if dispatcher == nil {
		return
	}
	if succeeded {
		dispatcher.NotifyRecoveredAsync(job, exec, int(streak.PreviousFailures))
		return
	}
	job.ConsecutiveFailures = streak.ConsecutiveFailures
	dispatcher.NotifyFailureAsync(job, exec, int(streak.ConsecutiveFailures))
}

// cleanText makes job output storable: PostgreSQL rejects NUL bytes and invalid UTF-8.
func cleanText(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.ReplaceAll(strings.ToValidUTF8(*s, "\uFFFD"), "\x00", "\uFFFD")
	return &v
}
