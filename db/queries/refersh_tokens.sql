-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens
    (id, session_id, token_hash, family_id, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT rt.*, s.user_id, s.status AS session_status, s.expires_at AS session_expires_at
FROM refresh_tokens rt
JOIN sessions s ON s.id = rt.session_id
WHERE rt.token_hash = $1
LIMIT 1;

-- name: RevokeRefreshToken :execrows
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeActiveRefreshTokensForSession :execrows
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE session_id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :execrows
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, NOW())
WHERE family_id = $1;

-- name: RotateRefreshToken :execrows
UPDATE refresh_tokens
SET revoked_at = NOW(), replaced_by_token_id = $2
WHERE id = $1 AND revoked_at IS NULL AND expires_at > NOW();

-- name: MarkRefreshTokenReuseDetected :exec
UPDATE refresh_tokens SET reuse_detected_at = NOW() WHERE id = $1;
