-- name: CreateUser :one
INSERT INTO users (id, email, phone, fk_role_id, display_name)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserById :one
SELECT * FROM users WHERE id = $1 LIMIT 1;

-- name: GetUserByEmailOrPhone :one
SELECT * FROM users
WHERE
    (sqlc.narg('email')::text IS NOT NULL AND email = sqlc.narg('email'))
    OR
    (sqlc.narg('phone')::text IS NOT NULL AND phone = sqlc.narg('phone'))
LIMIT 1;

-- name: UpdateUserEmialVerifiedAt :exec
UPDATE users
SET email_verified_at = NOW(), updated_at = NOW()
WHERE id = $1;

-- name: UpdateUserStatus :exec
UPDATE users SET status = $2, updated_at = NOW() WHERE id = $1;
