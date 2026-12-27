package engine

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pm6422/luix-go/id"
	"github.com/pm6422/luix-scheduler/internal/alert"
	"github.com/pm6422/luix-scheduler/internal/auth"
	"github.com/pm6422/luix-scheduler/internal/db"
	"github.com/pm6422/luix-scheduler/internal/executor"
	"github.com/pm6422/luix-scheduler/internal/model"
)

const (
	interruptedMessage = "Interrupted by scheduler restart"
	// interruptFlush bounds how long Shutdown waits for interrupted runs to save their result.
	interruptFlush = time.Second
)

// Runner executes jobs asynchronously in goroutines with concurrency guards,
// credential resolution, exponential backoff retries, async callback dispatch, and alert fan-out.
type Runner struct {
	queries            *db.Queries
	lockManager        *LockManager
	credentialResolver *auth.CredentialResolver
	alertDispatcher    *alert.Dispatcher
	appURL             string
	executors          map[string]executor.JobExecutor

	// runCtx is cancelled when Shutdown gives up waiting for running attempts.
	runCtx    context.Context
	interrupt context.CancelFunc

	mu       sync.Mutex // guards stopped, and running.Add against running.Wait
	stopped  bool
	stopping chan struct{} // closed when Shutdown begins; ends retry backoffs
	running  sync.WaitGroup
}

func NewRunner(
	queries *db.Queries,
	lockManager *LockManager,
	resolver *auth.CredentialResolver,
	dispatcher *alert.Dispatcher,
	appURL string,
	execList []executor.JobExecutor,
) *Runner {
	m := make(map[string]executor.JobExecutor, len(execList))
	for _, ex := range execList {
		if ex != nil {
			m[ex.Type()] = ex
		}
	}
	runCtx, interrupt := context.WithCancel(context.Background())
	return &Runner{
		queries:            queries,
		lockManager:        lockManager,
		credentialResolver: resolver,
		alertDispatcher:    dispatcher,
		appURL:             strings.TrimRight(strings.TrimSpace(appURL), "/"),
		executors:          m,
		runCtx:             runCtx,
		interrupt:          interrupt,
		stopping:           make(chan struct{}),
	}
}

// RecoverInterrupted marks synchronous executions left RUNNING by a previous process as failed.
// It must be called at startup, before any job is triggered.
func (r *Runner) RecoverInterrupted(ctx context.Context) error {
	now := time.Now().UTC()
	msg := interruptedMessage
	n, err := r.queries.FailInterruptedExecutions(ctx, db.FailInterruptedExecutionsParams{
		ErrorMessage: &msg,
		FinishedAt:   &now,
	})
	if err != nil {
		return err
	}
	if n > 0 {
		slog.Warn("Marked interrupted executions as failed.", "count", n)
	}
	return nil
}

// Shutdown stops accepting triggers and waits up to grace for running jobs. Attempts still
// running after that are cancelled and recorded as interrupted.
func (r *Runner) Shutdown(grace time.Duration) {
	r.mu.Lock()
	if !r.stopped {
		r.stopped = true
		close(r.stopping)
	}
	r.mu.Unlock()

	done := make(chan struct{})
	go func() {
		r.running.Wait()
		close(done)
	}()

	select {
	case <-done:
		r.interrupt()
		return
	case <-time.After(grace):
	}
	slog.Warn("Interrupting jobs that are still running...", "waited", grace.String())
	r.interrupt()
	select {
	case <-done:
	case <-time.After(interruptFlush):
		slog.Warn("Some interrupted jobs did not stop in time; the next startup marks them as failed.")
	}
}

// TriggerAsync launches a job execution on a background goroutine and returns its initial runId.
func (r *Runner) TriggerAsync(jobID, triggerType string) string {
	runID := id.NextIDString()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		slog.Warn("Scheduler is shutting down; ignoring trigger.", "jobId", jobID, "triggerType", triggerType)
		return runID
	}
	r.running.Go(func() {
		r.ExecuteSync(r.runCtx, jobID, runID, triggerType)
	})
	return runID
}

// ExecuteSync runs the job synchronously (used by background goroutines and tests).
// Cancelling runCtx interrupts the current attempt; its outcome is still saved.
func (r *Runner) ExecuteSync(runCtx context.Context, jobID, initialRunID, initialTriggerType string) {
	ctx := context.WithoutCancel(runCtx)
	job, err := db.Retry(ctx, func() (db.JobDefinition, error) { return r.queries.GetJobByID(ctx, jobID) })
	if errors.Is(err, pgx.ErrNoRows) {
		slog.Warn("Job no longer exists; skipping trigger.", "jobId", jobID)
		return
	}
	if err != nil {
		slog.Error("Failed to load job; this trigger was lost.", "jobId", jobID, "triggerType", initialTriggerType, "err", err)
		return
	}

	acquired := false
	lockOwner := initialRunID
	if job.ConcurrencyPolicy == "FORBID" {
		acquired = r.lockManager.TryAcquire(jobID, initialRunID)
		if !acquired {
			now := time.Now().UTC()
			zeroMs := int64(0)
			errMsg := "Previous execution is still running; skipped due to FORBID concurrency policy"
			_, err := r.createExecution(ctx, db.CreateExecutionParams{
				ID:           initialRunID,
				JobID:        jobID,
				TriggerType:  initialTriggerType,
				Status:       "SKIPPED",
				Attempt:      1,
				ErrorMessage: &errMsg,
				StartedAt:    now,
				FinishedAt:   &now,
				DurationMs:   &zeroMs,
			})
			if err != nil {
				slog.Error("Failed to save skipped execution.", "job", job.Name, "runId", initialRunID, "err", err)
			}
			slog.Info("Skipped a job because of its FORBID concurrency policy.", "job", job.Name, "runId", initialRunID)
			return
		}
	}

	awaitingCallback := false
	defer func() {
		if acquired && !awaitingCallback {
			r.lockManager.Release(jobID, lockOwner)
		}
	}()

	lockOwner, awaitingCallback = r.runWithRetries(ctx, runCtx, job, initialRunID, initialTriggerType, acquired)
}

// runWithRetries uses ctx for database writes and runCtx for the attempts themselves.
func (r *Runner) runWithRetries(ctx, runCtx context.Context, job db.JobDefinition, initialRunID, initialTriggerType string, holdsLock bool) (string, bool) {
	maxAttempts := 1 + int(job.MaxRetries)
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	backoffBase := int(job.RetryBackoffSec)
	if backoffBase < 1 {
		backoffBase = 1
	}
	asyncMode := job.ExecutionMode == "ASYNC_CALLBACK"

	awaitingCallback := false
	interrupted := false
	lockOwner := initialRunID
	var lastExec *db.JobExecution

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		runID := initialRunID
		if attempt > 1 {
			runID = id.NextIDString()
		}
		if holdsLock && runID != lockOwner {
			r.lockManager.ReplaceOwner(job.ID, lockOwner, runID)
			lockOwner = runID
		}

		triggerType := initialTriggerType
		if attempt > 1 {
			triggerType = "RETRY"
		}
		attemptStart := time.Now().UTC()
		if attempt == 1 {
			if err := r.queries.SetJobLastRun(ctx, db.SetJobLastRunParams{ID: job.ID, LastRunAt: &attemptStart}); err != nil {
				slog.Error("Failed to update lastRunAt.", "job", job.Name, "err", err)
			}
		}

		var callbackToken, callbackURL, callbackHash string
		if asyncMode {
			callbackToken = GenerateCallbackToken()
			callbackURL = r.buildCallbackURL(runID)
			callbackHash = HashCallbackToken(callbackToken)
		}

		execParams := db.CreateExecutionParams{
			ID:                runID,
			JobID:             job.ID,
			TriggerType:       triggerType,
			Status:            "RUNNING",
			Attempt:           int32(attempt),
			CallbackTokenHash: model.PgText(callbackHash),
			StartedAt:         attemptStart,
		}
		_, createErr := r.createExecution(ctx, execParams)
		if createErr != nil {
			slog.Error("Failed to save execution.", "job", job.Name, "runId", runID, "err", createErr)
		}

		var result executor.ExecutionResult
		if asyncMode && createErr != nil {
			// Its callback could never be matched to a run.
			result = executor.Failed(nil, "", "Could not save the run, so the request was not sent", true)
		} else {
			result = r.dispatchSingleAttempt(runCtx, job, runID, triggerType, int32(attempt), callbackURL, callbackToken)
		}

		if result.Status != "SUCCEEDED" && result.Status != "RUNNING" && runCtx.Err() != nil {
			interrupted = true
			if asyncMode && createErr == nil {
				// The target may have accepted the request already: keep the record open for
				// its callback, or for the watchdog to time out.
				awaitingCallback = true
				slog.Warn("Async job interrupted while being dispatched.", "job", job.Name, "runId", runID)
				break
			}
			msg := interruptedMessage
			if result.ErrorMessage != nil {
				msg += ": " + *result.ErrorMessage
			}
			result.Status = "FAILED"
			result.ErrorMessage = &msg
		}

		if asyncMode && result.Status == "RUNNING" {
			if err := r.queries.SaveAcceptedResponse(ctx, db.SaveAcceptedResponseParams{
				ID:              runID,
				HttpStatus:      result.HTTPStatus,
				ResponseSnippet: cleanText(result.ResponseSnippet),
			}); err != nil {
				slog.Error("Failed to save the async response.", "job", job.Name, "runId", runID, "err", err)
			}
			awaitingCallback = true
			slog.Info("Job accepted for async callback.", "job", job.Name, "runId", runID, "httpStatus", result.HTTPStatus)
			break
		}

		finishedAt := time.Now().UTC()
		durationMs := finishedAt.Sub(attemptStart).Milliseconds()
		execParams.Status = result.Status
		execParams.HttpStatus = result.HTTPStatus
		execParams.ResponseSnippet = cleanText(result.ResponseSnippet)
		execParams.ErrorMessage = cleanText(result.ErrorMessage)
		execParams.CallbackTokenHash = model.PgText("")
		execParams.FinishedAt = &finishedAt
		execParams.DurationMs = &durationMs

		savedExec, err := r.finishAttempt(ctx, execParams, createErr == nil)
		if errors.Is(err, pgx.ErrNoRows) {
			if asyncMode {
				slog.Info("Run already finished by its callback.", "job", job.Name, "runId", runID)
			} else {
				slog.Warn("Execution or job was deleted while running.", "job", job.Name, "runId", runID)
			}
			return lockOwner, false
		}
		if err != nil {
			// Keep the result in memory so the failure streak and alerts still work.
			slog.Error("Failed to save execution result.", "job", job.Name, "runId", runID, "status", result.Status, "err", err)
			savedExec = executionFromParams(execParams)
		}
		lastExec = &savedExec

		slog.Info("Job attempt finished.",
			"job", job.Name,
			"runId", runID,
			"attempt", attempt,
			"maxAttempts", maxAttempts,
			"status", result.Status,
			"durationMs", durationMs,
		)

		if result.Status == "SUCCEEDED" {
			break
		}
		if interrupted || !result.Retryable || attempt >= maxAttempts {
			break
		}

		shift := attempt - 1
		if shift > 10 {
			shift = 10
		}
		sleepDur := time.Duration(backoffBase*(1<<shift)) * time.Second
		slog.Info("Scheduling a job retry...", "job", job.Name, "nextAttempt", attempt+1, "backoff", sleepDur.String())
		timer := time.NewTimer(sleepDur)
		select {
		case <-timer.C:
		case <-r.stopping:
			timer.Stop()
			slog.Warn("Scheduler is shutting down; skipping remaining retries.", "job", job.Name)
			goto postRun
		}
	}

postRun:
	// A run awaiting its callback, or interrupted by a restart, has no outcome yet.
	if !awaitingCallback && !interrupted && lastExec != nil {
		RecordOutcome(ctx, r.queries, r.alertDispatcher, *lastExec)
	}
	return lockOwner, awaitingCallback
}

func (r *Runner) createExecution(ctx context.Context, p db.CreateExecutionParams) (db.JobExecution, error) {
	return db.Retry(ctx, func() (db.JobExecution, error) { return r.queries.CreateExecution(ctx, p) })
}

// finishAttempt saves an attempt's result; created tells whether its RUNNING row was saved.
func (r *Runner) finishAttempt(ctx context.Context, p db.CreateExecutionParams, created bool) (db.JobExecution, error) {
	if !created {
		return r.createExecution(ctx, p)
	}
	return FinishExecution(ctx, r.queries, db.FinishExecutionParams{
		ID:              p.ID,
		Status:          p.Status,
		HttpStatus:      p.HttpStatus,
		ResponseSnippet: p.ResponseSnippet,
		ErrorMessage:    p.ErrorMessage,
		FinishedAt:      *p.FinishedAt,
		DurationMs:      *p.DurationMs,
	})
}

func executionFromParams(p db.CreateExecutionParams) db.JobExecution {
	return db.JobExecution{
		ID:                p.ID,
		JobID:             p.JobID,
		TriggerType:       p.TriggerType,
		Status:            p.Status,
		Attempt:           p.Attempt,
		HttpStatus:        p.HttpStatus,
		ResponseSnippet:   p.ResponseSnippet,
		ErrorMessage:      p.ErrorMessage,
		CallbackTokenHash: p.CallbackTokenHash,
		StartedAt:         p.StartedAt,
		FinishedAt:        p.FinishedAt,
		DurationMs:        p.DurationMs,
	}
}

func (r *Runner) dispatchSingleAttempt(ctx context.Context, job db.JobDefinition, runID, triggerType string, attempt int32, callbackURL, callbackToken string) executor.ExecutionResult {
	execImpl, ok := r.executors[job.ExecutorType]
	if !ok {
		return executor.Failed(nil, "", "No executor registered for type: "+job.ExecutorType, false)
	}

	authHeaders := make(map[string]string)
	var resolvedHTTPTarget *executor.HTTPTargetConfig
	var secretsToRedact []string

	if job.ExecutorType == "HTTP" {
		var rawTarget executor.HTTPTargetConfig
		if err := json.Unmarshal([]byte(job.TargetConfig), &rawTarget); err == nil {
			resolved, secrets, err := executor.ResolveHTTPTarget(ctx, r.queries, r.credentialResolver.Crypto(), rawTarget)
			if err != nil {
				return executor.Failed(nil, "", "Failed to resolve template variables: "+err.Error(), false)
			}
			resolvedHTTPTarget = &resolved
			secretsToRedact = secrets
		}

		if job.CredentialID.Valid && strings.TrimSpace(job.CredentialID.String) != "" {
			cred, err := r.queries.GetCredentialByID(ctx, job.CredentialID.String)
			if err != nil {
				return executor.Failed(nil, "", "Credential not found: "+job.CredentialID.String, false)
			}
			var signingCtx *auth.SigningRequestContext
			if resolvedHTTPTarget != nil {
				signingCtx = buildSigningContextFromTarget(*resolvedHTTPTarget)
			}
			resolvedHeaders, err := r.credentialResolver.ResolveHeaders(ctx, cred, signingCtx)
			if err != nil {
				return executor.Failed(nil, "", executor.RedactSecrets("Credential resolution failed: "+err.Error(), secretsToRedact), false)
			}
			authHeaders = resolvedHeaders
		}
	}

	return execImpl.Execute(ctx, executor.ExecutionContext{
		RunID:              runID,
		Job:                job,
		AuthHeaders:        authHeaders,
		TriggerType:        triggerType,
		Attempt:            attempt,
		CallbackURL:        callbackURL,
		CallbackToken:      callbackToken,
		ResolvedHTTPTarget: resolvedHTTPTarget,
		SecretsToRedact:    secretsToRedact,
	})
}

func (r *Runner) buildCallbackURL(runID string) string {
	base := r.appURL
	if base == "" {
		base = "http://localhost:3005"
	}
	return base + "/api/callbacks/" + runID
}

func buildSigningContextFromTarget(target executor.HTTPTargetConfig) *auth.SigningRequestContext {
	method := strings.TrimSpace(target.Method)
	if method == "" {
		method = "POST"
	}
	body := ""
	if target.Body != nil && executor.SupportsBody(method) {
		body = *target.Body
	}
	return &auth.SigningRequestContext{
		Method: method,
		URL:    target.URL,
		Body:   body,
	}
}
