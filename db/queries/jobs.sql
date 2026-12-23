-- name: ListJobsOrderByGroupName :many
SELECT id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
       timezone, executor_type, target_config, credential_id, execution_mode,
       timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
       consecutive_failures, last_run_at, next_run_at, created_at, updated_at
FROM job_definition
ORDER BY project_group ASC, name ASC;

-- name: ListEnabledJobs :many
SELECT id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
       timezone, executor_type, target_config, credential_id, execution_mode,
       timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
       consecutive_failures, last_run_at, next_run_at, created_at, updated_at
FROM job_definition
WHERE enabled = TRUE
ORDER BY project_group ASC, name ASC;

-- name: ListTop5UpcomingJobs :many
SELECT id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
       timezone, executor_type, target_config, credential_id, execution_mode,
       timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
       consecutive_failures, last_run_at, next_run_at, created_at, updated_at
FROM job_definition
WHERE enabled = TRUE AND next_run_at IS NOT NULL
ORDER BY next_run_at ASC
LIMIT 5;

-- name: ListDistinctProjectGroups :many
SELECT DISTINCT project_group
FROM job_definition
ORDER BY project_group ASC;

-- name: GetJobByID :one
SELECT id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
       timezone, executor_type, target_config, credential_id, execution_mode,
       timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
       consecutive_failures, last_run_at, next_run_at, created_at, updated_at
FROM job_definition
WHERE id = $1;

-- name: CountJobs :one
SELECT COUNT(*) FROM job_definition;

-- name: CountEnabledJobs :one
SELECT COUNT(*) FROM job_definition WHERE enabled = TRUE;

-- name: CountJobsByCredentialID :one
SELECT COUNT(*) FROM job_definition WHERE credential_id = $1;

-- name: CreateJob :one
INSERT INTO job_definition (
    id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
    timezone, executor_type, target_config, credential_id, execution_mode,
    timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
    consecutive_failures, last_run_at, next_run_at, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12,
    $13, $14, $15, $16,
    $17, $18, $19, $20, $21
)
RETURNING id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
          timezone, executor_type, target_config, credential_id, execution_mode,
          timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
          consecutive_failures, last_run_at, next_run_at, created_at, updated_at;

-- name: UpdateJobConfig :one
-- Leaves the run state (consecutive_failures, last_run_at) to RecordJobOutcome and SetJobLastRun.
UPDATE job_definition
SET project_group      = sqlc.arg('project_group'),
    name               = sqlc.arg('name'),
    enabled            = sqlc.arg('enabled'),
    schedule_type      = sqlc.arg('schedule_type'),
    cron_expr          = sqlc.arg('cron_expr'),
    interval_sec       = sqlc.arg('interval_sec'),
    timezone           = sqlc.arg('timezone'),
    executor_type      = sqlc.arg('executor_type'),
    target_config      = sqlc.arg('target_config'),
    credential_id      = sqlc.arg('credential_id'),
    execution_mode     = sqlc.arg('execution_mode'),
    timeout_sec        = sqlc.arg('timeout_sec'),
    max_retries        = sqlc.arg('max_retries'),
    retry_backoff_sec  = sqlc.arg('retry_backoff_sec'),
    concurrency_policy = sqlc.arg('concurrency_policy'),
    next_run_at        = sqlc.arg('next_run_at'),
    updated_at         = sqlc.arg('updated_at')
WHERE id = sqlc.arg('id')
RETURNING id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
          timezone, executor_type, target_config, credential_id, execution_mode,
          timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
          consecutive_failures, last_run_at, next_run_at, created_at, updated_at;

-- name: SetJobEnabled :exec
UPDATE job_definition SET enabled = $2, updated_at = $3 WHERE id = $1;

-- name: SetJobSchedule :exec
UPDATE job_definition SET enabled = $2, next_run_at = $3 WHERE id = $1;

-- name: AdvanceJobSchedule :exec
-- Called when a timer fires. A next_run_at later than the fired time belongs to a newer
-- schedule and is kept.
UPDATE job_definition
SET enabled = sqlc.arg('enabled'), next_run_at = sqlc.arg('next_run_at')
WHERE id = sqlc.arg('id') AND enabled = TRUE
  AND next_run_at <= sqlc.arg('fired_at')::timestamptz;

-- name: SetJobLastRun :exec
UPDATE job_definition SET last_run_at = $2 WHERE id = $1;

-- name: RecordJobOutcome :one
WITH prev AS (
    SELECT p.id, p.consecutive_failures FROM job_definition p WHERE p.id = sqlc.arg('id') FOR UPDATE
)
UPDATE job_definition j
SET consecutive_failures = CASE WHEN sqlc.arg('succeeded')::boolean THEN 0 ELSE prev.consecutive_failures + 1 END
FROM prev
WHERE j.id = prev.id
RETURNING prev.consecutive_failures AS previous_failures, j.consecutive_failures;

-- name: DeleteJobByID :exec
DELETE FROM job_definition WHERE id = $1;
