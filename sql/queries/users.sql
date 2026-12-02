-- name: CreateUser :one
INSERT INTO users (id, created_at, updated_at, email, hashed_password)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users
WHERE email=$1;

-- name: DeleteUsers :one
DELETE FROM users
WHERE 1=1
RETURNING *;

-- name: UpdateUserCredentials :one
UPDATE users
SET email=$2, hashed_password=$3, updated_at=$4
WHERE id=$1
RETURNING *;

-- name: UpdateChirpyRedStatus :one
UPDATE users
SET is_chirpy_red=$2, updated_at=$3
WHERE id=$1
RETURNING *;
