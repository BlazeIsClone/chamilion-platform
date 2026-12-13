-- name: FindUserIDBySubject :one
SELECT coalesce(app_find_user_id(@subject::text), '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS id;

-- name: UpsertUser :one
SELECT app_upsert_user(@subject::text, @email::text, @name::text)::uuid AS id;

-- name: GetUser :one
SELECT id, email, name, created_at FROM users WHERE id = @id;
