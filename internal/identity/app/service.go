// Package app implements identity use cases. REST (and later MCP) handlers call these;
// they contain no business logic of their own.
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/audit"
	"github.com/blazeisclone/chamilion-platform/internal/identity/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/auth"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

type Service struct {
	store     Store
	verifier  auth.Verifier
	inviteTTL time.Duration
	appURL    string
	now       func() time.Time
}

func NewService(store Store, verifier auth.Verifier, inviteTTL time.Duration, appURL string) *Service {
	return &Service{store: store, verifier: verifier, inviteTTL: inviteTTL,
		appURL: strings.TrimRight(appURL, "/"), now: time.Now}
}

// Require returns Forbidden unless the caller's role in the active workspace has p.
func Require(ctx context.Context, p domain.Permission) error {
	if !domain.Role(reqctx.Role(ctx)).Can(p) {
		return errs.Forbidden("forbidden", "your role does not allow this action")
	}
	return nil
}

// ResolveUser maps a verified identity to a local user id, creating the user on first sight.
func (s *Service) ResolveUser(ctx context.Context, id auth.Identity) (uuid.UUID, error) {
	var userID uuid.UUID
	err := s.store.Anon(ctx, func(r AnonRepo) error {
		var err error
		userID, err = r.FindUserIDBySubject(ctx, id.Subject)
		return err
	})
	if err != nil {
		return uuid.Nil, errs.Normalize(err)
	}
	if userID != uuid.Nil {
		return userID, nil
	}
	if id.Email == "" {
		if id, err = s.verifier.Profile(ctx, id); err != nil {
			return uuid.Nil, errs.Internal(err)
		}
	}
	email, ok := domain.NormalizeEmail(id.Email)
	if !ok {
		return uuid.Nil, errs.Unauthenticated("identity has no valid email")
	}
	err = s.store.Anon(ctx, func(r AnonRepo) error {
		var err error
		userID, err = r.UpsertUser(ctx, id.Subject, email, strings.TrimSpace(id.Name))
		return err
	})
	return userID, errs.Normalize(err)
}

// ResolveMembership returns the caller's role in workspaceID. Non-members get NotFound,
// so the response is the same whether or not the workspace exists.
func (s *Service) ResolveMembership(ctx context.Context, workspaceID uuid.UUID) (domain.Role, error) {
	var (
		role      domain.Role
		suspended bool
	)
	err := s.store.User(ctx, func(r UserRepo) error {
		var err error
		role, suspended, err = r.GetMyMembership(ctx, workspaceID)
		return err
	})
	if err != nil {
		if e := errs.From(err); e.Kind == errs.KindNotFound {
			return "", errs.NotFound("workspace")
		}
		return "", errs.Normalize(err)
	}
	if suspended {
		return "", errs.Forbidden("workspace_suspended", "this workspace is suspended")
	}
	return role, nil
}

type Me struct {
	User       domain.User
	Workspaces []domain.WorkspaceSummary
}

func (s *Service) GetMe(ctx context.Context) (Me, error) {
	var me Me
	err := s.store.User(ctx, func(r UserRepo) error {
		var err error
		if me.User, err = r.GetUser(ctx, reqctx.UserID(ctx)); err != nil {
			return err
		}
		me.Workspaces, err = r.ListMyWorkspaces(ctx)
		return err
	})
	return me, errs.Normalize(err)
}

func (s *Service) CreateWorkspace(ctx context.Context, in domain.WorkspaceInput) (domain.Workspace, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if f := in.Validate(); len(f) > 0 {
		return domain.Workspace{}, errs.Validation(f)
	}
	var ws domain.Workspace
	err := s.store.User(ctx, func(r UserRepo) error {
		id, err := r.CreateWorkspace(ctx, in)
		if err != nil {
			return err
		}
		ws, err = r.GetWorkspaceByID(ctx, id)
		return err
	})
	if e := errs.From(err); e != nil {
		if e.Code == "already_exists" {
			return ws, errs.Conflict("slug_taken", "that workspace address is already taken")
		}
		return ws, e
	}
	return ws, nil
}

func (s *Service) GetWorkspace(ctx context.Context) (domain.Workspace, error) {
	if err := Require(ctx, domain.PermWorkspaceRead); err != nil {
		return domain.Workspace{}, err
	}
	var ws domain.Workspace
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		var err error
		ws, err = r.GetWorkspace(ctx)
		return err
	})
	return ws, errs.Normalize(err)
}

func (s *Service) UpdateWorkspace(ctx context.Context, p domain.WorkspacePatch) (domain.Workspace, error) {
	for _, perm := range p.RequiredPermissions() {
		if err := Require(ctx, perm); err != nil {
			return domain.Workspace{}, err
		}
	}
	if p.Currency != nil {
		c := strings.ToUpper(strings.TrimSpace(*p.Currency))
		p.Currency = &c
	}
	if p.Name != nil {
		n := strings.TrimSpace(*p.Name)
		p.Name = &n
	}
	if f := p.Validate(); len(f) > 0 {
		return domain.Workspace{}, errs.Validation(f)
	}
	var ws domain.Workspace
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		var err error
		if ws, err = r.UpdateWorkspace(ctx, p); err != nil {
			return err
		}
		return r.Audit(ctx, audit.Entry{Action: "workspace.updated", TargetType: "workspace",
			TargetID: ws.ID.String(), Metadata: map[string]any{"fields": p.ChangedFields()}})
	})
	return ws, errs.Normalize(err)
}

func (s *Service) ListMembers(ctx context.Context) ([]domain.MemberView, error) {
	if err := Require(ctx, domain.PermMembersRead); err != nil {
		return nil, err
	}
	var ms []domain.MemberView
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		var err error
		ms, err = r.ListMembers(ctx)
		return err
	})
	return ms, errs.Normalize(err)
}

func memberErr(err error) error {
	switch {
	case errors.Is(err, domain.ErrLastOwner):
		return errs.Conflict("last_owner", err.Error())
	case errors.Is(err, domain.ErrMemberNotFound):
		return errs.NotFound("member")
	case errors.Is(err, domain.ErrNotPermitted), errors.Is(err, domain.ErrOwnerViaTransfer):
		return errs.Forbidden("forbidden", err.Error())
	}
	return err
}

func (s *Service) ChangeRole(ctx context.Context, target uuid.UUID, role domain.Role) error {
	if _, err := domain.ParseRole(string(role)); err != nil {
		return errs.Validation(map[string]string{"role": "unknown role"})
	}
	if err := Require(ctx, domain.PermMembersRead); err != nil {
		return err
	}
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		members, err := r.LockMembers(ctx) // serializes concurrent changes in this workspace
		if err != nil {
			return err
		}
		if err := domain.CheckRoleChange(members, reqctx.UserID(ctx), target, role); err != nil {
			return memberErr(err)
		}
		ok, err := r.UpdateMemberRole(ctx, target, role)
		if err != nil {
			return err
		}
		if !ok {
			return errs.NotFound("member")
		}
		return r.Audit(ctx, audit.Entry{Action: "member.role_changed", TargetType: "user",
			TargetID: target.String(), Metadata: map[string]any{"role": role}})
	})
	return errs.Normalize(err)
}

func (s *Service) RemoveMember(ctx context.Context, target uuid.UUID) error {
	if err := Require(ctx, domain.PermMembersRead); err != nil {
		return err
	}
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		members, err := r.LockMembers(ctx)
		if err != nil {
			return err
		}
		if err := domain.CheckRemoval(members, reqctx.UserID(ctx), target); err != nil {
			return memberErr(err)
		}
		ok, err := r.DeleteMember(ctx, target)
		if err != nil {
			return err
		}
		if !ok {
			return errs.NotFound("member")
		}
		return r.Audit(ctx, audit.Entry{Action: "member.removed", TargetType: "user", TargetID: target.String()})
	})
	return errs.Normalize(err)
}

// CreatedInvite includes the one-time link. The raw token is never stored.
type CreatedInvite struct {
	Invite domain.Invite
	Link   string
}

func (s *Service) CreateInvite(ctx context.Context, email string, role domain.Role) (CreatedInvite, error) {
	norm, ok := domain.NormalizeEmail(email)
	fields := map[string]string{}
	if !ok {
		fields["email"] = "must be a valid email address"
	}
	if _, err := domain.ParseRole(string(role)); err != nil || role == domain.RoleOwner {
		fields["role"] = "must be admin, staff or viewer"
	}
	if len(fields) > 0 {
		return CreatedInvite{}, errs.Validation(fields)
	}
	if !domain.CanInvite(domain.Role(reqctx.Role(ctx)), role) {
		return CreatedInvite{}, errs.Forbidden("forbidden", "your role does not allow inviting members")
	}
	token, hash, err := newToken()
	if err != nil {
		return CreatedInvite{}, errs.Internal(err)
	}
	var out CreatedInvite
	err = s.store.Tenant(ctx, func(r TenantRepo) error {
		inv, err := r.CreateInvite(ctx, norm, role, hash, s.now().Add(s.inviteTTL), reqctx.UserID(ctx))
		if err != nil {
			return err
		}
		out = CreatedInvite{Invite: inv, Link: s.appURL + "/invite/" + token}
		return r.Audit(ctx, audit.Entry{Action: "invite.created", TargetType: "invite",
			TargetID: inv.ID.String(), Metadata: map[string]any{"email": norm, "role": role}})
	})
	if e := errs.From(err); e != nil {
		if e.Code == "already_exists" {
			return out, errs.Conflict("invite_pending", "an invite for this email is already pending")
		}
		return out, e
	}
	return out, nil
}

func (s *Service) ListInvites(ctx context.Context) ([]domain.Invite, error) {
	if err := Require(ctx, domain.PermInvitesManage); err != nil {
		return nil, err
	}
	var invs []domain.Invite
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		var err error
		invs, err = r.ListOpenInvites(ctx)
		return err
	})
	return invs, errs.Normalize(err)
}

func (s *Service) RevokeInvite(ctx context.Context, id uuid.UUID) error {
	if err := Require(ctx, domain.PermInvitesManage); err != nil {
		return err
	}
	err := s.store.Tenant(ctx, func(r TenantRepo) error {
		ok, err := r.RevokeInvite(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return errs.NotFound("invite")
		}
		return r.Audit(ctx, audit.Entry{Action: "invite.revoked", TargetType: "invite", TargetID: id.String()})
	})
	return errs.Normalize(err)
}

// AcceptInvite attaches the current user to the invite's workspace and returns its id.
func (s *Service) AcceptInvite(ctx context.Context, token string) (uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return uuid.Nil, errs.NotFound("invite")
	}
	sum := sha256.Sum256(raw)
	var wsID uuid.UUID
	err = s.store.User(ctx, func(r UserRepo) error {
		var err error
		wsID, err = r.AcceptInvite(ctx, sum[:])
		return err
	})
	return wsID, errs.Normalize(err)
}

// newToken returns a 256-bit random URL-safe token and its sha256.
func newToken() (string, []byte, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(raw)
	return base64.RawURLEncoding.EncodeToString(raw), sum[:], nil
}
