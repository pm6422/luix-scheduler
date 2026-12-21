-- name: ListAlertChannelsOrderByName :many
SELECT id, name, channel_type, config_encrypted, enabled, fail_threshold, created_at, updated_at
FROM alert_channel
ORDER BY name ASC;

-- name: ListEnabledAlertChannelsByType :many
SELECT id, name, channel_type, config_encrypted, enabled, fail_threshold, created_at, updated_at
FROM alert_channel
WHERE enabled = TRUE AND channel_type = $1
ORDER BY name ASC;

-- name: GetAlertChannelByID :one
SELECT id, name, channel_type, config_encrypted, enabled, fail_threshold, created_at, updated_at
FROM alert_channel
WHERE id = $1;

-- name: UpsertAlertChannel :one
INSERT INTO alert_channel (id, name, channel_type, config_encrypted, enabled, fail_threshold, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (id) DO UPDATE SET
    name             = EXCLUDED.name,
    channel_type     = EXCLUDED.channel_type,
    config_encrypted = EXCLUDED.config_encrypted,
    enabled          = EXCLUDED.enabled,
    fail_threshold   = EXCLUDED.fail_threshold,
    updated_at       = EXCLUDED.updated_at
RETURNING id, name, channel_type, config_encrypted, enabled, fail_threshold, created_at, updated_at;

-- name: DeleteAlertChannelByID :exec
DELETE FROM alert_channel WHERE id = $1;
