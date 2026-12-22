-- +goose Up
CREATE TABLE IF NOT EXISTS app_variable (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    is_secret BOOLEAN NOT NULL DEFAULT TRUE,
    value_encrypted TEXT NOT NULL,
    description VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS app_variable;
