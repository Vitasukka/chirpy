-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (token, created_at, updated_at, user_id, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;
-- name: GetRefreshToken :one
SELECT * FROM refresh_tokens
WHERE token=$1;
-- name: GetUserByRefreshToken :one
SELECT u.* FROM users u
JOIN refresh_tokens rt ON u.id=rt.user_id
WHERE rt.token=$1;
-- name: RevokeRefreshToken :one
UPDATE refresh_tokens
SET revoked_at=$2, updated_at=$2
WHERE token=$1
RETURNING *;
