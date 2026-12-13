-- name: CreateInvite :one
INSERT INTO workspace_invites (workspace_id, email, role, token_hash, expires_at, invited_by)
VALUES (app_current_tenant(), @email, @role, @token_hash, @expires_at, @invited_by)
RETURNING id, email, role, expires_at, created_at;

-- name: ListOpenInvites :many
SELECT id, email, role, expires_at, invited_by, created_at
FROM workspace_invites
WHERE workspace_id = app_current_tenant() AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY created_at DESC, id;

-- name: RevokeInvite :execrows
UPDATE workspace_invites SET revoked_at = now()
WHERE workspace_id = app_current_tenant() AND id = @id
  AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: AcceptInvite :one
SELECT app_accept_invite(@token_hash::bytea, @source::text, @request_id::text)::uuid AS workspace_id;
