-- name: GetExecutionByID :one
SELECT id, job_id, trigger_type, status, attempt, http_status,
       response_snippet, error_message, callback_token_hash,
       started_at, finished_at, duration_ms
FROM job_execution
WHERE id = $1;

-- name: CreateExecution :one
INSERT INTO job_execution (
    id, job_id, trigger_type, status, attempt, http_status,
    response_snippet, error_message, callback_token_hash,
    started_at, finished_at, duration_ms
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9,
    $10, $11, $12
)
RETURNING id, job_id, trigger_type, status, attempt, http_status,
          response_snippet, error_message, callback_token_hash,
          started_at, finished_at, duration_ms;

-- name: SaveAcceptedResponse :exec
-- Leaves the status alone: the callback may already have finished the run.
UPDATE job_execution
SET http_status      = COALESCE(http_status, sqlc.narg('http_status')),
    response_snippet = COALESCE(response_snippet, sqlc.narg('response_snippet'))
WHERE id = sqlc.arg('id');

-- name: FinishExecution :one
-- Returns no row when the run was already finished, so only one of the runner, the callback
-- and the watchdog can decide its outcome.
UPDATE job_execution
SET status              = sqlc.arg('status'),
    http_status         = COALESCE(sqlc.narg('http_status'), http_status),
    response_snippet    = COALESCE(sqlc.narg('response_snippet'), response_snippet),
    error_message       = sqlc.narg('error_message'),
    callback_token_hash = NULL,
    finished_at         = sqlc.arg('finished_at')::timestamptz,
    duration_ms         = sqlc.arg('duration_ms')::bigint
WHERE id = sqlc.arg('id') AND status = 'RUNNING'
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
