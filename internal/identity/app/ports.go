package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/audit"
	"github.com/blazeisclone/chamilion-platform/internal/identity/domain"
)

// Store opens transactions with the right RLS scope. Implemented in identity/infra.
type Store interface {
	Anon(ctx context.Context, fn func(AnonRepo) error) error
	User(ctx context.Context, fn func(UserRepo) error) error
	Tenant(ctx context.Context, fn func(TenantRepo) error) error
}

// AnonRepo: no user and no tenant. Only identity resolution.
type AnonRepo interface {
	FindUserIDBySubject(ctx context.Context, subject string) (uuid.UUID, error)
	UpsertUser(ctx context.Context, subject, email, name string) (uuid.UUID, error)
}

// UserRepo: the current user is known, no active tenant.
type UserRepo interface {
	GetUser(ctx context.Context, id uuid.UUID) (domain.User, error)
	ListMyWorkspaces(ctx context.Context) ([]domain.WorkspaceSummary, error)
	GetMyMembership(ctx context.Context, workspaceID uuid.UUID) (domain.Role, bool, error)
	CreateWorkspace(ctx context.Context, in domain.WorkspaceInput) (uuid.UUID, error)
	GetWorkspaceByID(ctx context.Context, id uuid.UUID) (domain.Workspace, error)
	AcceptInvite(ctx context.Context, tokenHash []byte) (uuid.UUID, error)
}

// TenantRepo: scoped to the active workspace by RLS.
type TenantRepo interface {
	GetWorkspace(ctx context.Context) (domain.Workspace, error)
	UpdateWorkspace(ctx context.Context, p domain.WorkspacePatch) (domain.Workspace, error)
	ListMembers(ctx context.Context) ([]domain.MemberView, error)
	LockMembers(ctx context.Context) ([]domain.Member, error)
	UpdateMemberRole(ctx context.Context, userID uuid.UUID, role domain.Role) (bool, error)
	DeleteMember(ctx context.Context, userID uuid.UUID) (bool, error)
	CreateInvite(ctx context.Context, email string, role domain.Role, tokenHash []byte, expiresAt time.Time, invitedBy uuid.UUID) (domain.Invite, error)
	ListOpenInvites(ctx context.Context) ([]domain.Invite, error)
	RevokeInvite(ctx context.Context, id uuid.UUID) (bool, error)
	Audit(ctx context.Context, e audit.Entry) error
}
