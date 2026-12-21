-- name: ListCredentialsOrderByName :many
SELECT id, name, auth_type, config_encrypted, description, created_at, updated_at
FROM auth_credential
ORDER BY name ASC;

-- name: GetCredentialByID :one
SELECT id, name, auth_type, config_encrypted, description, created_at, updated_at
FROM auth_credential
WHERE id = $1;

-- name: CredentialExistsByName :one
SELECT EXISTS (
    SELECT 1 FROM auth_credential WHERE name = $1
);

-- name: CredentialExistsByNameAndIDNot :one
SELECT EXISTS (
    SELECT 1 FROM auth_credential WHERE name = $1 AND id <> $2
);

-- name: UpsertCredential :one
INSERT INTO auth_credential (id, name, auth_type, config_encrypted, description, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
    name             = EXCLUDED.name,
    auth_type        = EXCLUDED.auth_type,
    config_encrypted = EXCLUDED.config_encrypted,
    description      = EXCLUDED.description,
    updated_at       = EXCLUDED.updated_at
RETURNING id, name, auth_type, config_encrypted, description, created_at, updated_at;

-- name: DeleteCredentialByID :exec
DELETE FROM auth_credential WHERE id = $1;
