// Package infra implements identity persistence with sqlc over the RLS-scoped
// transactions from platform/db.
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
	"github.com/blazeisclone/chamilion-platform/internal/identity/infra/sqlcgen"
	"github.com/blazeisclone/chamilion-platform/internal/platform/db"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

type Store struct{ db *db.DB }

func NewStore(d *db.DB) *Store { return &Store{db: d} }

var _ app.Store = (*Store)(nil)

func (s *Store) Anon(ctx context.Context, fn func(app.AnonRepo) error) error {
	return s.db.WithAnonTx(ctx, func(tx pgx.Tx) error { return fn(&repo{q: sqlcgen.New(tx), tx: tx}) })
}

func (s *Store) User(ctx context.Context, fn func(app.UserRepo) error) error {
	return s.db.WithUserTx(ctx, func(tx pgx.Tx) error { return fn(&repo{q: sqlcgen.New(tx), tx: tx}) })
}

func (s *Store) Tenant(ctx context.Context, fn func(app.TenantRepo) error) error {
	return s.db.WithTenantTx(ctx, func(tx pgx.Tx) error { return fn(&repo{q: sqlcgen.New(tx), tx: tx}) })
}

// repo implements all three repo interfaces; the RLS scope of the transaction decides
// what it can actually see.
type repo struct {
	q  *sqlcgen.Queries
	tx pgx.Tx
}

func (r *repo) FindUserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error) {
	return r.q.FindUserIDBySubject(ctx, subject)
}

func (r *repo) UpsertUser(ctx context.Context, subject, email, name string) (uuid.UUID, error) {
	return r.q.UpsertUser(ctx, sqlcgen.UpsertUserParams{Subject: subject, Email: email, Name: name})
}

func (r *repo) GetUser(ctx context.Context, id uuid.UUID) (domain.User, error) {
	u, err := r.q.GetUser(ctx, id)
	return domain.User{ID: u.ID, Email: u.Email, Name: u.Name, CreatedAt: u.CreatedAt}, err
}

func (r *repo) ListMyWorkspaces(ctx context.Context) ([]domain.WorkspaceSummary, error) {
	rows, err := r.q.ListMyWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.WorkspaceSummary, len(rows))
	for i, w := range rows {
		out[i] = domain.WorkspaceSummary{ID: w.ID, Name: w.Name, Slug: w.Slug,
			Role: domain.Role(w.Role), Suspended: w.SuspendedAt != nil}
	}
	return out, nil
}

func (r *repo) GetMyMembership(ctx context.Context, workspaceID uuid.UUID) (domain.Role, bool, error) {
	m, err := r.q.GetMyMembership(ctx, workspaceID)
	return domain.Role(m.Role), m.SuspendedAt != nil, err
}

func (r *repo) CreateWorkspace(ctx context.Context, in domain.WorkspaceInput) (uuid.UUID, error) {
	return r.q.CreateWorkspace(ctx, sqlcgen.CreateWorkspaceParams{
		Name: in.Name, Slug: in.Slug, Currency: in.Currency,
		Source: string(reqctx.SourceOf(ctx)), RequestID: reqctx.RequestID(ctx),
	})
}

func (r *repo) GetWorkspaceByID(ctx context.Context, id uuid.UUID) (domain.Workspace, error) {
	w, err := r.q.GetWorkspaceByID(ctx, id)
	return toWorkspace(w), err
}

func (r *repo) AcceptInvite(ctx context.Context, tokenHash []byte) (uuid.UUID, error) {
	return r.q.AcceptInvite(ctx, sqlcgen.AcceptInviteParams{
		TokenHash: tokenHash, Source: string(reqctx.SourceOf(ctx)), RequestID: reqctx.RequestID(ctx),
	})
}

func (r *repo) GetWorkspace(ctx context.Context) (domain.Workspace, error) {
	w, err := r.q.GetWorkspace(ctx)
	return toWorkspace(w), err
}

func (r *repo) UpdateWorkspace(ctx context.Context, p domain.WorkspacePatch) (domain.Workspace, error) {
	w, err := r.q.UpdateWorkspace(ctx, sqlcgen.UpdateWorkspaceParams{
		Name: p.Name, Currency: p.Currency, InvoicePrefix: p.InvoicePrefix,
		QuotePrefix: p.QuotePrefix, PaymentDetailsText: p.PaymentDetailsText,
	})
	return toWorkspace(w), err
}

func (r *repo) ListMembers(ctx context.Context) ([]domain.MemberView, error) {
	rows, err := r.q.ListMembers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.MemberView, len(rows))
	for i, m := range rows {
		out[i] = domain.MemberView{UserID: m.UserID, Email: m.Email, Name: m.Name,
			Role: domain.Role(m.Role), JoinedAt: m.CreatedAt}
	}
	return out, nil
}

func (r *repo) LockMembers(ctx context.Context) ([]domain.Member, error) {
	rows, err := r.q.LockMembers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Member, len(rows))
	for i, m := range rows {
		out[i] = domain.Member{UserID: m.UserID, Role: domain.Role(m.Role)}
	}
	return out, nil
}

func (r *repo) UpdateMemberRole(ctx context.Context, userID uuid.UUID, role domain.Role) (bool, error) {
	n, err := r.q.UpdateMemberRole(ctx, sqlcgen.UpdateMemberRoleParams{UserID: userID, Role: string(role)})
	return n == 1, err
}

func (r *repo) DeleteMember(ctx context.Context, userID uuid.UUID) (bool, error) {
	n, err := r.q.DeleteMember(ctx, userID)
	return n == 1, err
}

func (r *repo) CreateInvite(ctx context.Context, email string, role domain.Role, tokenHash []byte, expiresAt time.Time, invitedBy uuid.UUID) (domain.Invite, error) {
	inv, err := r.q.CreateInvite(ctx, sqlcgen.CreateInviteParams{
		Email: email, Role: string(role), TokenHash: tokenHash, ExpiresAt: expiresAt, InvitedBy: invitedBy,
	})
	return domain.Invite{ID: inv.ID, Email: inv.Email, Role: domain.Role(inv.Role),
		ExpiresAt: inv.ExpiresAt, InvitedBy: invitedBy, CreatedAt: inv.CreatedAt}, err
}

func (r *repo) ListOpenInvites(ctx context.Context) ([]domain.Invite, error) {
	rows, err := r.q.ListOpenInvites(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Invite, len(rows))
	for i, v := range rows {
		out[i] = domain.Invite{ID: v.ID, Email: v.Email, Role: domain.Role(v.Role),
			ExpiresAt: v.ExpiresAt, InvitedBy: v.InvitedBy, CreatedAt: v.CreatedAt}
	}
	return out, nil
}

func (r *repo) RevokeInvite(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := r.q.RevokeInvite(ctx, id)
	return n == 1, err
}

func (r *repo) Audit(ctx context.Context, e audit.Entry) error {
	return auditinfra.Write(ctx, r.tx, e)
}

func toWorkspace(w sqlcgen.Workspace) domain.Workspace {
	return domain.Workspace{
		ID: w.ID, Name: w.Name, Slug: w.Slug, Currency: w.Currency,
		InvoicePrefix: w.InvoicePrefix, QuotePrefix: w.QuotePrefix,
		PaymentDetailsText: w.PaymentDetailsText, Suspended: w.SuspendedAt != nil,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}
