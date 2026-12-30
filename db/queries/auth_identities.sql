-- name: CreateAuthIdentity :one
INSERT INTO auth_identities
 (id, user_id, provider_id, provider_subject, provider_email, provider_email_verified, last_login_at, password_hash)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetAuthIdentityByProviderSub :one
SELECT * FROM auth_identities
WHERE provider_id = $1 AND provider_subject = $2
LIMIT 1;

-- name: GetAuthProviderByCode :one
SELECT * FROM auth_providers WHERE code = $1 AND enabled = true LIMIT 1;


-- name: ListAuthIdenttiesByUser :many
SELECT ai.*, ap.code AS provider_code, ap.display_name AS provider_name 
FROM auth_identities ai
JOIN auth_providers ap ON ai.provider_id = ap.id
WHERE ai.user_id = $1
ORDER BY ai.created_at;

-- name: UpdateIdentityLastLogin :exec
UPDATE auth_identities SET last_login_at = NOW() WHERE id = $1;

-- name: DeleteAuthIdentityForUser :exec
UPDATE auth_identities SET is_deleted = true WHERE id = $1 AND user_id = $2;
