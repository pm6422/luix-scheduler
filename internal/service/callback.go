package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/web"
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

// ParseCallback reads the outcome a downstream service reports. The body may have any
// format: a JSON object or form fields are read as a CallbackPayload, and other text is kept
// as the message. status, from the query, needs no particular body and wins over it.
func ParseCallback(status, contentType string, body []byte) (*CallbackPayload, error) {
	text := strings.TrimSpace(strings.TrimPrefix(string(body), "\uFEFF"))
	p := &CallbackPayload{}
	switch {
	case strings.HasPrefix(text, "{"):
		if err := p.readJSON(text); err != nil {
			if strings.TrimSpace(status) == "" {
				// It may well have been the report of a failure.
				return nil, web.Invalid("The callback body is not valid JSON")
			}
			p.Message = text
		}
	case p.readForm(contentType, text):
	default:
		if word := strings.Trim(text, `"`); isCallbackStatus(word) {
			p.Status = word
		}
		p.Message = text
	}
	if strings.TrimSpace(status) != "" {
		p.Status = status
	}
	return p, nil
}

func (p *CallbackPayload) readJSON(text string) error {
	var fields struct{ Status, Message, Error, HTTPStatus json.RawMessage }
	if err := json.NewDecoder(strings.NewReader(text)).Decode(&fields); err != nil {
		return err
	}
	// A value that is no text, such as an error object, is kept as it was sent.
	plain := func(raw json.RawMessage) string {
		var s *string
		if json.Unmarshal(raw, &s) != nil {
			return string(raw)
		}
		if s == nil {
			return ""
		}
		return *s
	}
	p.Status, p.Message, p.Error = plain(fields.Status), plain(fields.Message), plain(fields.Error)
	_ = json.Unmarshal(fields.HTTPStatus, &p.HTTPStatus)
	if p.Status == "" && p.Message == "" && p.Error == "" {
		p.Message = text // fields of its own, which are at least shown in the log
	}
	return nil
}

// readForm reports whether the body has form fields that belong to a callback. curl calls
// every body a form, so the content type alone says little.
func (p *CallbackPayload) readForm(contentType, text string) bool {
	if kind, _, _ := mime.ParseMediaType(contentType); kind != "application/x-www-form-urlencoded" {
		return false
	}
	form, err := url.ParseQuery(text)
	if err != nil || !(form.Has("status") || form.Has("message") || form.Has("error")) {
		return false
	}
	p.Status, p.Message, p.Error = form.Get("status"), form.Get("message"), form.Get("error")
	if n, err := strconv.ParseInt(form.Get("httpStatus"), 10, 32); err == nil {
		code := int32(n)
		p.HTTPStatus = &code
	}
	return true
}

func isCallbackStatus(word string) bool {
	_, err := resolveCallbackStatus(&CallbackPayload{Status: word})
	return word != "" && err == nil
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
		return CallbackResponse{}, web.NotFound("Execution not found: %s", runID)
	}
	if err != nil {
		return CallbackResponse{}, err
	}
	if exec.Status != "RUNNING" {
		return CallbackResponse{}, web.Conflict("Execution already finalized with status: %s", exec.Status)
	}
	if !engine.MatchCallbackToken(rawToken, exec.CallbackTokenHash.String) {
		return CallbackResponse{}, web.Fail(http.StatusUnauthorized, "Invalid or missing callback token")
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
		msg = truncateCallbackSnippet(msg)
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
		return CallbackResponse{}, web.Conflict("Execution already finalized")
	}
	if err != nil {
		return CallbackResponse{}, err
	}
	// The run is finished now, even if the caller disconnects.
	engine.RecordOutcome(context.WithoutCancel(ctx), s.queries, s.alertDispatcher, savedExec)

	if s.lockManager != nil {
		s.lockManager.Release(exec.JobID, exec.ID)
	}
	slog.Info("Async callback finalized.", "runId", runID, "jobId", exec.JobID, "status", targetStatus, "durationMs", durationMs)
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
		return "", web.Invalid("Unsupported callback status: %s (expected SUCCEEDED or FAILED)", payload.Status)
	}
}

func truncateCallbackSnippet(text string) string {
	runes := []rune(text)
	if len(runes) <= maxCallbackSnippetChars {
		return text
	}
	return string(runes[:maxCallbackSnippetChars]) + "\n...[truncated]"
}
