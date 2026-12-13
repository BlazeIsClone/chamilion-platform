// Package infra implements identity persistence with plain pgx over the RLS-scoped
// transactions from platform/db.
//
// Each repository method keeps its SQL in a constant right above it and scans straight
// into domain types. Tenant-owned queries filter on app_current_tenant() as well as
// relying on RLS, so a missing filter is caught twice.
package infra

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/blazeisclone/chamilion-platform/internal/audit"
	auditinfra "github.com/blazeisclone/chamilion-platform/internal/audit/infra"
	"github.com/blazeisclone/chamilion-platform/internal/identity/app"
	"github.com/blazeisclone/chamilion-platform/internal/identity/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/db"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

type Store struct{ db *db.DB }

func NewStore(d *db.DB) *Store { return &Store{db: d} }

var _ app.Store = (*Store)(nil)

func (s *Store) Anon(ctx context.Context, fn func(app.AnonRepo) error) error {
	return s.db.WithAnonTx(ctx, func(tx pgx.Tx) error { return fn(&repo{tx: tx}) })
}

func (s *Store) User(ctx context.Context, fn func(app.UserRepo) error) error {
	return s.db.WithUserTx(ctx, func(tx pgx.Tx) error { return fn(&repo{tx: tx}) })
}

func (s *Store) Tenant(ctx context.Context, fn func(app.TenantRepo) error) error {
	return s.db.WithTenantTx(ctx, func(tx pgx.Tx) error { return fn(&repo{tx: tx}) })
}

// repo implements all three repo interfaces; the RLS scope of the transaction decides
// what it can actually see.
type repo struct{ tx pgx.Tx }

// ---- users ----

const findUserIDBySubjectSQL = `
SELECT coalesce(app_find_user_id($1), '00000000-0000-0000-0000-000000000000'::uuid)`

// FindUserIDBySubject returns uuid.Nil when no user has this subject yet.
func (r *repo) FindUserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.tx.QueryRow(ctx, findUserIDBySubjectSQL, subject).Scan(&id)
	return id, err
}

const upsertUserSQL = `SELECT app_upsert_user($1, $2, $3)`

func (r *repo) UpsertUser(ctx context.Context, subject, email, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.tx.QueryRow(ctx, upsertUserSQL, subject, email, name).Scan(&id)
	return id, err
}

const getUserSQL = `SELECT id, email, name, created_at FROM users WHERE id = $1`

func (r *repo) GetUser(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := r.tx.QueryRow(ctx, getUserSQL, id).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	return u, err
}

// ---- workspaces ----

// workspaceColumns is the column list scanWorkspace expects, in order.
const workspaceColumns = `id, name, slug, currency, invoice_prefix, quote_prefix,
  payment_details_text, suspended_at, created_at, updated_at`

func scanWorkspace(row pgx.Row) (domain.Workspace, error) {
	var (
		w           domain.Workspace
		suspendedAt *time.Time
	)
	err := row.Scan(&w.ID, &w.Name, &w.Slug, &w.Currency, &w.InvoicePrefix, &w.QuotePrefix,
		&w.PaymentDetailsText, &suspendedAt, &w.CreatedAt, &w.UpdatedAt)
	w.Suspended = suspendedAt != nil
	return w, err
}

const listMyWorkspacesSQL = `
SELECT w.id, w.name, w.slug, w.suspended_at, m.role
FROM memberships m
JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = app_current_user()
ORDER BY w.name, w.id`

func (r *repo) ListMyWorkspaces(ctx context.Context) ([]domain.WorkspaceSummary, error) {
	rows, _ := r.tx.Query(ctx, listMyWorkspacesSQL)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.WorkspaceSummary, error) {
		var (
			w           domain.WorkspaceSummary
			suspendedAt *time.Time
		)
		err := row.Scan(&w.ID, &w.Name, &w.Slug, &suspendedAt, &w.Role)
		w.Suspended = suspendedAt != nil
		return w, err
	})
}

const getMyMembershipSQL = `
SELECT m.role, w.suspended_at
FROM memberships m
JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = app_current_user() AND m.workspace_id = $1`

// GetMyMembership is used by tenant resolution: is the current user a member of this
// workspace, and is the workspace suspended?
func (r *repo) GetMyMembership(ctx context.Context, workspaceID uuid.UUID) (domain.Role, bool, error) {
	var (
		role        domain.Role
		suspendedAt *time.Time
	)
	err := r.tx.QueryRow(ctx, getMyMembershipSQL, workspaceID).Scan(&role, &suspendedAt)
	return role, suspendedAt != nil, err
}

const createWorkspaceSQL = `
SELECT app_create_workspace(@name, @slug, @currency, @source, @request_id)`

func (r *repo) CreateWorkspace(ctx context.Context, in domain.WorkspaceInput) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.tx.QueryRow(ctx, createWorkspaceSQL, pgx.NamedArgs{
		"name": in.Name, "slug": in.Slug, "currency": in.Currency,
		"source": string(reqctx.SourceOf(ctx)), "request_id": reqctx.RequestID(ctx),
	}).Scan(&id)
	return id, err
}

const getWorkspaceByIDSQL = `SELECT ` + workspaceColumns + ` FROM workspaces WHERE id = $1`

func (r *repo) GetWorkspaceByID(ctx context.Context, id uuid.UUID) (domain.Workspace, error) {
	return scanWorkspace(r.tx.QueryRow(ctx, getWorkspaceByIDSQL, id))
}

const getWorkspaceSQL = `SELECT ` + workspaceColumns + ` FROM workspaces WHERE id = app_current_tenant()`

func (r *repo) GetWorkspace(ctx context.Context) (domain.Workspace, error) {
	return scanWorkspace(r.tx.QueryRow(ctx, getWorkspaceSQL))
}

// updateWorkspaceSQL applies a partial update: a NULL parameter keeps the current value.
const updateWorkspaceSQL = `
UPDATE workspaces SET
  name                 = coalesce(@name, name),
  currency             = coalesce(@currency, currency),
  invoice_prefix       = coalesce(@invoice_prefix, invoice_prefix),
  quote_prefix         = coalesce(@quote_prefix, quote_prefix),
  payment_details_text = coalesce(@payment_details_text, payment_details_text)
WHERE id = app_current_tenant()
RETURNING ` + workspaceColumns

func (r *repo) UpdateWorkspace(ctx context.Context, p domain.WorkspacePatch) (domain.Workspace, error) {
	return scanWorkspace(r.tx.QueryRow(ctx, updateWorkspaceSQL, pgx.NamedArgs{
		"name": p.Name, "currency": p.Currency, "invoice_prefix": p.InvoicePrefix,
		"quote_prefix": p.QuotePrefix, "payment_details_text": p.PaymentDetailsText,
	}))
}

// ---- members ----

const listMembersSQL = `
SELECT m.user_id, u.email, u.name, m.role, m.created_at
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = app_current_tenant()
ORDER BY m.created_at, m.user_id`

func (r *repo) ListMembers(ctx context.Context) ([]domain.MemberView, error) {
	rows, _ := r.tx.Query(ctx, listMembersSQL)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.MemberView, error) {
		var m domain.MemberView
		err := row.Scan(&m.UserID, &m.Email, &m.Name, &m.Role, &m.JoinedAt)
		return m, err
	})
}

// lockMembersSQL locks every membership row of the active workspace. It serializes role
// changes so the last-owner rule cannot be raced by concurrent demotions.
const lockMembersSQL = `
SELECT user_id, role FROM memberships
WHERE workspace_id = app_current_tenant()
ORDER BY user_id
FOR UPDATE`

func (r *repo) LockMembers(ctx context.Context) ([]domain.Member, error) {
	rows, _ := r.tx.Query(ctx, lockMembersSQL)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Member, error) {
		var m domain.Member
		err := row.Scan(&m.UserID, &m.Role)
		return m, err
	})
}

const updateMemberRoleSQL = `
UPDATE memberships SET role = $2
WHERE workspace_id = app_current_tenant() AND user_id = $1`

// UpdateMemberRole reports whether a membership was updated (false: not a member).
func (r *repo) UpdateMemberRole(ctx context.Context, userID uuid.UUID, role domain.Role) (bool, error) {
	tag, err := r.tx.Exec(ctx, updateMemberRoleSQL, userID, role)
	return tag.RowsAffected() == 1, err
}

const deleteMemberSQL = `
DELETE FROM memberships
WHERE workspace_id = app_current_tenant() AND user_id = $1`

func (r *repo) DeleteMember(ctx context.Context, userID uuid.UUID) (bool, error) {
	tag, err := r.tx.Exec(ctx, deleteMemberSQL, userID)
	return tag.RowsAffected() == 1, err
}

// ---- invites ----

const createInviteSQL = `
INSERT INTO workspace_invites (workspace_id, email, role, token_hash, expires_at, invited_by)
VALUES (app_current_tenant(), @email, @role, @token_hash, @expires_at, @invited_by)
RETURNING id, created_at`

func (r *repo) CreateInvite(ctx context.Context, email string, role domain.Role, tokenHash []byte, expiresAt time.Time, invitedBy uuid.UUID) (domain.Invite, error) {
	inv := domain.Invite{Email: email, Role: role, ExpiresAt: expiresAt, InvitedBy: invitedBy}
	err := r.tx.QueryRow(ctx, createInviteSQL, pgx.NamedArgs{
		"email": email, "role": role, "token_hash": tokenHash,
		"expires_at": expiresAt, "invited_by": invitedBy,
	}).Scan(&inv.ID, &inv.CreatedAt)
	return inv, err
}

const listOpenInvitesSQL = `
SELECT id, email, role, expires_at, invited_by, created_at
FROM workspace_invites
WHERE workspace_id = app_current_tenant() AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY created_at DESC, id`

func (r *repo) ListOpenInvites(ctx context.Context) ([]domain.Invite, error) {
	rows, _ := r.tx.Query(ctx, listOpenInvitesSQL)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Invite, error) {
		var v domain.Invite
		err := row.Scan(&v.ID, &v.Email, &v.Role, &v.ExpiresAt, &v.InvitedBy, &v.CreatedAt)
		return v, err
	})
}

const revokeInviteSQL = `
UPDATE workspace_invites SET revoked_at = now()
WHERE workspace_id = app_current_tenant() AND id = $1
  AND accepted_at IS NULL AND revoked_at IS NULL`

func (r *repo) RevokeInvite(ctx context.Context, id uuid.UUID) (bool, error) {
	tag, err := r.tx.Exec(ctx, revokeInviteSQL, id)
	return tag.RowsAffected() == 1, err
}

const acceptInviteSQL = `SELECT app_accept_invite($1, $2, $3)`

func (r *repo) AcceptInvite(ctx context.Context, tokenHash []byte) (uuid.UUID, error) {
	var workspaceID uuid.UUID
	err := r.tx.QueryRow(ctx, acceptInviteSQL,
		tokenHash, string(reqctx.SourceOf(ctx)), reqctx.RequestID(ctx)).Scan(&workspaceID)
	return workspaceID, err
}

// ---- audit ----

func (r *repo) Audit(ctx context.Context, e audit.Entry) error {
	return auditinfra.Write(ctx, r.tx, e)
}
