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

-- name: UpsertJob :one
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
ON CONFLICT (id) DO UPDATE SET
    project_group        = EXCLUDED.project_group,
    name                 = EXCLUDED.name,
    enabled              = EXCLUDED.enabled,
    schedule_type        = EXCLUDED.schedule_type,
    cron_expr            = EXCLUDED.cron_expr,
    interval_sec         = EXCLUDED.interval_sec,
    timezone             = EXCLUDED.timezone,
    executor_type        = EXCLUDED.executor_type,
    target_config        = EXCLUDED.target_config,
    credential_id        = EXCLUDED.credential_id,
    execution_mode       = EXCLUDED.execution_mode,
    timeout_sec          = EXCLUDED.timeout_sec,
    max_retries          = EXCLUDED.max_retries,
    retry_backoff_sec    = EXCLUDED.retry_backoff_sec,
    concurrency_policy   = EXCLUDED.concurrency_policy,
    consecutive_failures = EXCLUDED.consecutive_failures,
    last_run_at          = EXCLUDED.last_run_at,
    next_run_at          = EXCLUDED.next_run_at,
    updated_at           = EXCLUDED.updated_at
RETURNING id, project_group, name, enabled, schedule_type, cron_expr, interval_sec,
          timezone, executor_type, target_config, credential_id, execution_mode,
          timeout_sec, max_retries, retry_backoff_sec, concurrency_policy,
          consecutive_failures, last_run_at, next_run_at, created_at, updated_at;

-- name: DeleteJobByID :exec
DELETE FROM job_definition WHERE id = $1;
