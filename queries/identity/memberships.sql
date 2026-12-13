-- name: GetMyMembership :one
-- Used by tenant resolution: is the current user a member of this workspace?
SELECT m.role, w.suspended_at
FROM memberships m
JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = app_current_user() AND m.workspace_id = @workspace_id;

-- name: ListMembers :many
SELECT m.user_id, m.role, m.created_at, u.email, u.name
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = app_current_tenant()
ORDER BY m.created_at, m.user_id;

-- name: LockMembers :many
-- Locks every membership row of the active workspace. Serializes role changes so the
-- last-owner rule cannot be raced by concurrent demotions.
SELECT user_id, role FROM memberships
WHERE workspace_id = app_current_tenant()
ORDER BY user_id
FOR UPDATE;

-- name: UpdateMemberRole :execrows
UPDATE memberships SET role = @role
WHERE workspace_id = app_current_tenant() AND user_id = @user_id;

-- name: DeleteMember :execrows
DELETE FROM memberships
WHERE workspace_id = app_current_tenant() AND user_id = @user_id;
