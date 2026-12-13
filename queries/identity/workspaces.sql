-- name: CreateWorkspace :one
SELECT app_create_workspace(@name::text, @slug::text, @currency::text, @source::text, @request_id::text)::uuid AS id;

-- name: GetWorkspace :one
SELECT * FROM workspaces WHERE id = app_current_tenant();

-- name: ListMyWorkspaces :many
SELECT w.id, w.name, w.slug, w.suspended_at, m.role
FROM memberships m
JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = app_current_user()
ORDER BY w.name, w.id;

-- name: UpdateWorkspace :one
UPDATE workspaces SET
  name                 = coalesce(sqlc.narg(name)::text, name),
  currency             = coalesce(sqlc.narg(currency)::text, currency),
  invoice_prefix       = coalesce(sqlc.narg(invoice_prefix)::text, invoice_prefix),
  quote_prefix         = coalesce(sqlc.narg(quote_prefix)::text, quote_prefix),
  payment_details_text = coalesce(sqlc.narg(payment_details_text)::text, payment_details_text)
WHERE id = app_current_tenant()
RETURNING *;

-- name: GetWorkspaceByID :one
SELECT * FROM workspaces WHERE id = @id;
