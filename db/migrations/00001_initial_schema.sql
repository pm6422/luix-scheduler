-- +goose Up
-- Idempotent schema compatible with both fresh databases and existing Liquibase deployments.

CREATE TABLE IF NOT EXISTS auth_credential (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    auth_type VARCHAR(32) NOT NULL,
    config_encrypted TEXT NOT NULL,
    description VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS job_definition (
    id VARCHAR(36) PRIMARY KEY,
    project_group VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    schedule_type VARCHAR(20) NOT NULL,
    cron_expr VARCHAR(64),
    interval_sec INTEGER,
    timezone VARCHAR(64) NOT NULL DEFAULT 'UTC',
    executor_type VARCHAR(32) NOT NULL,
    target_config JSONB NOT NULL,
    credential_id VARCHAR(36) REFERENCES auth_credential(id),
    execution_mode VARCHAR(20) NOT NULL DEFAULT 'SYNC',
    timeout_sec INTEGER NOT NULL DEFAULT 30,
    max_retries INTEGER NOT NULL DEFAULT 0,
    retry_backoff_sec INTEGER NOT NULL DEFAULT 5,
    concurrency_policy VARCHAR(20) NOT NULL DEFAULT 'FORBID',
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    last_run_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_job_definition_project_group ON job_definition (project_group);
CREATE INDEX IF NOT EXISTS idx_job_definition_enabled ON job_definition (enabled);

CREATE TABLE IF NOT EXISTS job_execution (
    id VARCHAR(36) PRIMARY KEY,
    job_id VARCHAR(36) NOT NULL REFERENCES job_definition(id) ON DELETE CASCADE,
    trigger_type VARCHAR(20) NOT NULL,
    status VARCHAR(20) NOT NULL,
    attempt INTEGER NOT NULL DEFAULT 1,
    http_status INTEGER,
    response_snippet TEXT,
    error_message TEXT,
    callback_token_hash VARCHAR(64),
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    duration_ms BIGINT
);

CREATE INDEX IF NOT EXISTS idx_job_execution_job_started ON job_execution (job_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_job_execution_started_at ON job_execution (started_at DESC);
CREATE INDEX IF NOT EXISTS idx_job_execution_status ON job_execution (status);

CREATE TABLE IF NOT EXISTS alert_channel (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    channel_type VARCHAR(32) NOT NULL,
    config_encrypted TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    fail_threshold INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS app_user (
    id VARCHAR(36) PRIMARY KEY,
    oidc_sub VARCHAR(128) NOT NULL UNIQUE,
    email VARCHAR(255),
    display_name VARCHAR(128),
    picture_url TEXT,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    time_zone_id VARCHAR(64),
    time_format_id VARCHAR(16) DEFAULT '24H',
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_app_user_email ON app_user (email);

CREATE TABLE IF NOT EXISTS app_user_role (
    user_id VARCHAR(36) NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    role VARCHAR(64) NOT NULL,
    PRIMARY KEY (user_id, role)
);

CREATE INDEX IF NOT EXISTS idx_app_user_role_role ON app_user_role (role);

CREATE TABLE IF NOT EXISTS sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions (expiry);

-- +goose Down
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS app_user_role;
DROP TABLE IF EXISTS app_user;
DROP TABLE IF EXISTS alert_channel;
DROP TABLE IF EXISTS job_execution;
DROP TABLE IF EXISTS job_definition;
DROP TABLE IF EXISTS auth_credential;
