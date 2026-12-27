package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/web"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/model"
)

type CleanupPreview struct {
	MatchedCount  int64 `json:"matchedCount"`
	RetentionDays int   `json:"retentionDays"`
}

type ExecutionService struct {
	queries       *db.Queries
	retentionDays int
}

func NewExecutionService(queries *db.Queries, retentionDays int) *ExecutionService {
	return &ExecutionService{queries: queries, retentionDays: retentionDays}
}

func (s *ExecutionService) FindPage(ctx context.Context, jobID, status string, page, size int) (model.PageResult[model.LogViewDTO], error) {
	if page < 0 {
		page = 0
	}
	if size < 10 {
		size = 10
	}
	if size > 100 {
		size = 100
	}

	jobFilter := model.PgText(strings.TrimSpace(jobID))
	statusFilter := model.PgText(strings.ToUpper(strings.TrimSpace(status)))

	total, err := s.queries.CountExecutionsFiltered(ctx, db.CountExecutionsFilteredParams{
		JobID:  jobFilter,
		Status: statusFilter,
	})
	if err != nil {
		return model.PageResult[model.LogViewDTO]{}, err
	}

	execs, err := s.queries.ListExecutionsFiltered(ctx, db.ListExecutionsFilteredParams{
		JobID:     jobFilter,
		Status:    statusFilter,
		LimitVal:  int32(size),
		OffsetVal: int32(page * size),
	})
	if err != nil {
		return model.PageResult[model.LogViewDTO]{}, err
	}

	jobs, err := s.queries.ListJobsOrderByGroupName(ctx)
	if err != nil {
		return model.PageResult[model.LogViewDTO]{}, err
	}
	jobsByID := make(map[string]db.JobDefinition, len(jobs))
	for _, j := range jobs {
		jobsByID[j.ID] = j
	}

	views := make([]model.LogViewDTO, 0, len(execs))
	for _, e := range execs {
		j, ok := jobsByID[e.JobID]
		views = append(views, toLogView(e, j, ok))
	}
	return model.NewPageResult(views, page, size, total), nil
}

func (s *ExecutionService) GetByID(ctx context.Context, runID string) (model.LogViewDTO, error) {
	exec, err := s.queries.GetExecutionByID(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.LogViewDTO{}, web.Invalid("Execution not found: %s", runID)
	}
	if err != nil {
		return model.LogViewDTO{}, err
	}
	j, jErr := s.queries.GetJobByID(ctx, exec.JobID)
	return toLogView(exec, j, jErr == nil), nil
}

func (s *ExecutionService) HasRunning(ctx context.Context) (bool, error) {
	n, err := s.queries.CountExecutionsByStatus(ctx, "RUNNING")
	return n > 0, err
}

func (s *ExecutionService) DeleteByID(ctx context.Context, runID string) error {
	exec, err := s.queries.GetExecutionByID(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return web.Invalid("Execution not found: %s", runID)
	}
	if err != nil {
		return err
	}
	if exec.Status == "RUNNING" {
		return web.Conflict("Cannot delete a running execution log.")
	}
	_, err = s.queries.DeleteExecutionExcludingStatus(ctx, db.DeleteExecutionExcludingStatusParams{
		ID:     runID,
		Status: "RUNNING",
	})
	return err
}

func (s *ExecutionService) PreviewCleanup(ctx context.Context, jobID, status string, olderThanHours *int) (CleanupPreview, error) {
	var cutoff *time.Time
	if olderThanHours != nil && *olderThanHours > 0 {
		t := time.Now().UTC().Add(-time.Duration(*olderThanHours) * time.Hour)
		cutoff = &t
	}
	n, err := s.queries.CountExecutionsForCleanup(ctx, db.CountExecutionsForCleanupParams{
		JobID:  model.PgText(strings.TrimSpace(jobID)),
		Status: model.PgText(strings.ToUpper(strings.TrimSpace(status))),
		Cutoff: cutoff,
	})
	if err != nil {
		return CleanupPreview{}, err
	}
	return CleanupPreview{MatchedCount: n, RetentionDays: s.retentionDays}, nil
}

func (s *ExecutionService) Cleanup(ctx context.Context, jobID, status string, olderThanHours *int) (int64, error) {
	var cutoff *time.Time
	if olderThanHours != nil && *olderThanHours > 0 {
		t := time.Now().UTC().Add(-time.Duration(*olderThanHours) * time.Hour)
		cutoff = &t
	}
	deleted, err := s.queries.DeleteExecutionsForCleanup(ctx, db.DeleteExecutionsForCleanupParams{
		JobID:  model.PgText(strings.TrimSpace(jobID)),
		Status: model.PgText(strings.ToUpper(strings.TrimSpace(status))),
		Cutoff: cutoff,
	})
	if err != nil {
		return 0, err
	}
	if deleted > 0 {
		slog.Info("Cleaned up execution logs.", "deleted", deleted, "jobId", jobID, "status", status)
	}
	return deleted, nil
}

func toLogView(exec db.JobExecution, job db.JobDefinition, found bool) model.LogViewDTO {
	if !found {
		return model.LogViewDTO{
			Execution:    model.ExecutionToDTO(exec),
			JobName:      "(Deleted Job)",
			ProjectGroup: "-",
			ExecutorType: nil,
		}
	}
	et := job.ExecutorType
	return model.LogViewDTO{
		Execution:    model.ExecutionToDTO(exec),
		JobName:      job.Name,
		ProjectGroup: job.ProjectGroup,
		ExecutorType: &et,
	}
}
