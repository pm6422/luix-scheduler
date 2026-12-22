-- name: ListVariablesOrderByName :many
SELECT id, name, is_secret, value_encrypted, description, created_at, updated_at
FROM app_variable
ORDER BY name ASC;

-- name: GetVariableByID :one
SELECT id, name, is_secret, value_encrypted, description, created_at, updated_at
FROM app_variable
WHERE id = $1;

-- name: ListVariablesByIDs :many
SELECT id, name, is_secret, value_encrypted, description, created_at, updated_at
FROM app_variable
WHERE id = ANY($1::varchar[])
ORDER BY name ASC;

-- name: ListVariablesByNames :many
SELECT id, name, is_secret, value_encrypted, description, created_at, updated_at
FROM app_variable
WHERE name = ANY($1::varchar[])
ORDER BY name ASC;

-- name: VariableExistsByName :one
SELECT EXISTS (
    SELECT 1 FROM app_variable WHERE name = $1
);

-- name: VariableExistsByNameAndIDNot :one
SELECT EXISTS (
    SELECT 1 FROM app_variable WHERE name = $1 AND id <> $2
);

-- name: UpsertVariable :one
INSERT INTO app_variable (id, name, is_secret, value_encrypted, description, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
    name            = EXCLUDED.name,
    is_secret       = EXCLUDED.is_secret,
    value_encrypted = EXCLUDED.value_encrypted,
    description     = EXCLUDED.description,
    updated_at      = EXCLUDED.updated_at
RETURNING id, name, is_secret, value_encrypted, description, created_at, updated_at;

-- name: DeleteVariableByID :exec
DELETE FROM app_variable WHERE id = $1;

-- name: CountJobsByVariableID :one
SELECT COUNT(*)
FROM job_definition
WHERE (
    executor_type = 'SSH_SHELL'
    AND COALESCE(target_config->'env', '[]'::jsonb) @> jsonb_build_array(
        jsonb_build_object('source', 'VARIABLE', 'variableId', sqlc.arg(variable_id)::text)
    )
) OR (
    executor_type = 'HTTP'
    AND COALESCE(target_config->'variableIds', '[]'::jsonb) @> jsonb_build_array(sqlc.arg(variable_id)::text)
);

-- name: CountHTTPJobsByVariableID :one
SELECT COUNT(*)
FROM job_definition
WHERE executor_type = 'HTTP'
  AND COALESCE(target_config->'variableIds', '[]'::jsonb) @> jsonb_build_array(sqlc.arg(variable_id)::text);
