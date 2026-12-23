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

	var httpStatus *int32
	var snippet, errMsg *string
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

	savedExec, err := engine.FinishExecution(ctx, s.queries, db.FinishExecutionParams{
		ID:              exec.ID,
		Status:          targetStatus,
		HttpStatus:      httpStatus,
		ResponseSnippet: snippet,
		ErrorMessage:    errMsg,
		FinishedAt:      finishedAt,
		DurationMs:      durationMs,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return CallbackResponse{}, Conflict("Execution already finalized")
	}
	if err != nil {
		return CallbackResponse{}, err
	}
	// The run is finished now, even if the caller disconnects.
	engine.RecordOutcome(context.WithoutCancel(ctx), s.queries, s.alertDispatcher, savedExec)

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
