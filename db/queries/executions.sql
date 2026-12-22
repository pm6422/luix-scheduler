-- name: GetExecutionByID :one
SELECT id, job_id, trigger_type, status, attempt, http_status,
       response_snippet, error_message, callback_token_hash,
       started_at, finished_at, duration_ms
FROM job_execution
WHERE id = $1;

-- name: UpsertExecution :one
INSERT INTO job_execution (
    id, job_id, trigger_type, status, attempt, http_status,
    response_snippet, error_message, callback_token_hash,
    started_at, finished_at, duration_ms
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9,
    $10, $11, $12
)
ON CONFLICT (id) DO UPDATE SET
    trigger_type        = EXCLUDED.trigger_type,
    status              = EXCLUDED.status,
    attempt             = EXCLUDED.attempt,
    http_status         = EXCLUDED.http_status,
    response_snippet    = EXCLUDED.response_snippet,
    error_message       = EXCLUDED.error_message,
    callback_token_hash = EXCLUDED.callback_token_hash,
    started_at          = EXCLUDED.started_at,
    finished_at         = EXCLUDED.finished_at,
    duration_ms         = EXCLUDED.duration_ms
RETURNING id, job_id, trigger_type, status, attempt, http_status,
          response_snippet, error_message, callback_token_hash,
          started_at, finished_at, duration_ms;

-- name: ListPendingAsyncExecutions :many
SELECT id, job_id, trigger_type, status, attempt, http_status,
       response_snippet, error_message, callback_token_hash,
       started_at, finished_at, duration_ms
FROM job_execution
WHERE status = 'RUNNING' AND callback_token_hash IS NOT NULL
ORDER BY started_at ASC;

-- name: FailInterruptedExecutions :execrows
-- Synchronous runs cannot outlive the process, so any still RUNNING at startup were interrupted.
-- Rows with a callback token are async runs that may still receive their callback.
UPDATE job_execution
SET status = 'FAILED', error_message = $1, finished_at = $2
WHERE status = 'RUNNING' AND callback_token_hash IS NULL;

-- name: ListTop10RecentFailures :many
SELECT id, job_id, trigger_type, status, attempt, http_status,
       response_snippet, error_message, callback_token_hash,
       started_at, finished_at, duration_ms
FROM job_execution
WHERE status IN ('FAILED', 'TIMEOUT')
ORDER BY started_at DESC
LIMIT 10;

-- name: CountExecutionsByStatus :one
SELECT COUNT(*) FROM job_execution WHERE status = $1;

-- name: CountExecutionsAfter :one
SELECT COUNT(*) FROM job_execution WHERE started_at >= $1;

-- name: CountExecutionsByStatusAfter :one
SELECT COUNT(*) FROM job_execution WHERE status = $1 AND started_at >= $2;

-- name: CountFailedExecutionsAfter :one
SELECT COUNT(*) FROM job_execution WHERE status IN ('FAILED', 'TIMEOUT') AND started_at >= $1;

-- name: DeleteExecutionExcludingStatus :execrows
DELETE FROM job_execution WHERE id = $1 AND status <> $2;

-- name: DeleteExecutionsOlderThanExcludingStatus :execrows
DELETE FROM job_execution WHERE started_at < $1 AND status <> $2;

-- name: ListExecutionsFiltered :many
SELECT id, job_id, trigger_type, status, attempt, http_status,
       response_snippet, error_message, callback_token_hash,
       started_at, finished_at, duration_ms
FROM job_execution
WHERE (sqlc.narg('job_id')::varchar IS NULL OR job_id = sqlc.narg('job_id')::varchar)
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status')::varchar)
ORDER BY started_at DESC
LIMIT sqlc.arg('limit_val')::int OFFSET sqlc.arg('offset_val')::int;

-- name: CountExecutionsFiltered :one
SELECT COUNT(*)
FROM job_execution
WHERE (sqlc.narg('job_id')::varchar IS NULL OR job_id = sqlc.narg('job_id')::varchar)
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status')::varchar);

-- name: CountExecutionsForCleanup :one
SELECT COUNT(*)
FROM job_execution
WHERE status <> 'RUNNING'
  AND (sqlc.narg('job_id')::varchar IS NULL OR job_id = sqlc.narg('job_id')::varchar)
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status')::varchar)
  AND (sqlc.narg('cutoff')::timestamptz IS NULL OR started_at < sqlc.narg('cutoff')::timestamptz);

-- name: DeleteExecutionsForCleanup :execrows
DELETE FROM job_execution
WHERE status <> 'RUNNING'
  AND (sqlc.narg('job_id')::varchar IS NULL OR job_id = sqlc.narg('job_id')::varchar)
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status')::varchar)
  AND (sqlc.narg('cutoff')::timestamptz IS NULL OR started_at < sqlc.narg('cutoff')::timestamptz);
