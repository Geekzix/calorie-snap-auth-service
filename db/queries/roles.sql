-- name: CreateRole :one
INSERT INTO roles (name, description)
VALUES ($1, $2)
RETURNING *;

-- name: UpdateRole :exec
UPDATE roles
SET
    name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    updated_at = NOW()
WHERE id = $1;

-- name: GetAllRoles :many
SELECT * FROM roles ORDER BY updated_at DESC;

-- name: GetRoleByName :one
SELECT * FROM roles WHERE name = $1 LIMIT 1;
