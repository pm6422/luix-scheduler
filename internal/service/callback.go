package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/engine"
	"github.com/pm6422/luix-scheduler/internal/model"
)

const maxCallbackSnippetChars = 4096

type CallbackPayload struct {
	Status     string `json:"status"`
	Message    string `json:"message"`
	Error      string `json:"error"`
	HTTPStatus *int32 `json:"httpStatus"`
}

type CallbackResponse struct {
	RunID      string `json:"runId"`
	Status     string `json:"status"`
	DurationMs int64  `json:"durationMs"`
}

type AsyncCallbackService struct {
	queries         *db.Queries
	lockManager     *engine.LockManager
	alertDispatcher *alert.Dispatcher
}

func NewAsyncCallbackService(queries *db.Queries, lockManager *engine.LockManager, dispatcher *alert.Dispatcher) *AsyncCallbackService {
	return &AsyncCallbackService{
		queries:         queries,
		lockManager:     lockManager,
		alertDispatcher: dispatcher,
	}
}

func (s *AsyncCallbackService) HandleCallback(ctx context.Context, runID, rawToken string, payload *CallbackPayload) (CallbackResponse, error) {
	exec, err := s.queries.GetExecutionByID(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return CallbackResponse{}, NotFound("Execution not found: " + runID)
	}
	if err != nil {
		return CallbackResponse{}, err
	}
	if exec.Status != "RUNNING" {
		return CallbackResponse{}, Conflict("Execution already finalized with status: " + exec.Status)
	}
	if !engine.MatchCallbackToken(rawToken, exec.CallbackTokenHash.String) {
		return CallbackResponse{}, Unauthorized("Invalid or missing callback token")
	}

	targetStatus, err := resolveCallbackStatus(payload)
	if err != nil {
		return CallbackResponse{}, err
	}

	finishedAt := time.Now().UTC()
	durationMs := finishedAt.Sub(exec.StartedAt).Milliseconds()

	httpStatus := exec.HttpStatus
	snippet := exec.ResponseSnippet
	var errMsg *string
	if payload != nil {
		if payload.HTTPStatus != nil {
			httpStatus = payload.HTTPStatus
		}
		if strings.TrimSpace(payload.Message) != "" {
			t := truncateCallbackSnippet(payload.Message)
			snippet = &t
		}
	}
	if targetStatus == "FAILED" {
		msg := "Downstream reported FAILED"
		if payload != nil && strings.TrimSpace(payload.Error) != "" {
			msg = payload.Error
		} else if payload != nil && strings.TrimSpace(payload.Message) != "" {
			msg = payload.Message
		}
		errMsg = &msg
	}

	savedExec, err := s.queries.UpsertExecution(ctx, db.UpsertExecutionParams{
		ID:                exec.ID,
		JobID:             exec.JobID,
		TriggerType:       exec.TriggerType,
		Status:            targetStatus,
		Attempt:           exec.Attempt,
		HttpStatus:        httpStatus,
		ResponseSnippet:   snippet,
		ErrorMessage:      errMsg,
		CallbackTokenHash: model.PgText(""),
		StartedAt:         exec.StartedAt,
		FinishedAt:        &finishedAt,
		DurationMs:        &durationMs,
	})
	if err != nil {
		return CallbackResponse{}, err
	}

	if job, jErr := s.queries.GetJobByID(ctx, exec.JobID); jErr == nil {
		prevFailures := int(job.ConsecutiveFailures)
		if targetStatus == "SUCCEEDED" {
			job.ConsecutiveFailures = 0
		} else {
			job.ConsecutiveFailures = int32(prevFailures + 1)
		}
		savedJob, saveErr := s.queries.UpsertJob(ctx, db.UpsertJobParams{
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
			UpdatedAt:           finishedAt,
		})
		if saveErr == nil && s.alertDispatcher != nil {
			if targetStatus == "FAILED" {
				s.alertDispatcher.NotifyFailureAsync(savedJob, savedExec, int(savedJob.ConsecutiveFailures))
			} else if targetStatus == "SUCCEEDED" && prevFailures > 0 {
				s.alertDispatcher.NotifyRecoveredAsync(savedJob, savedExec, prevFailures)
			}
		}
	}

	if s.lockManager != nil {
		s.lockManager.Release(exec.JobID, exec.ID)
	}
	slog.Info("async callback finalized", "runId", runID, "jobId", exec.JobID, "status", targetStatus, "durationMs", durationMs)
	return CallbackResponse{
		RunID:      runID,
		Status:     targetStatus,
		DurationMs: durationMs,
	}, nil
}

func resolveCallbackStatus(payload *CallbackPayload) (string, error) {
	if payload == nil || strings.TrimSpace(payload.Status) == "" {
		if payload != nil && strings.TrimSpace(payload.Error) != "" {
			return "FAILED", nil
		}
		return "SUCCEEDED", nil
	}
	switch strings.ToUpper(strings.TrimSpace(payload.Status)) {
	case "SUCCEEDED", "SUCCESS", "OK", "COMPLETED":
		return "SUCCEEDED", nil
	case "FAILED", "FAILURE", "ERROR":
		return "FAILED", nil
	default:
		return "", BadRequest("Unsupported callback status: " + payload.Status + " (expected SUCCEEDED or FAILED)")
	}
}

func truncateCallbackSnippet(text string) string {
	runes := []rune(text)
	if len(runes) <= maxCallbackSnippetChars {
		return text
	}
	return string(runes[:maxCallbackSnippetChars]) + "\n...[truncated]"
}
