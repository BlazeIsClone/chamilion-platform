package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/identity/domain"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

// Response DTOs must match api/openapi.yaml: TestOpenAPIMatchesRoutes only checks routes.

type userDTO struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	Name  string    `json:"name"`
}

type workspaceSummaryDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Role      string    `json:"role"`
	Suspended bool      `json:"suspended"`
}

type meDTO struct {
	User       userDTO               `json:"user"`
	Workspaces []workspaceSummaryDTO `json:"workspaces"`
}

type workspaceDTO struct {
	ID                     uuid.UUID `json:"id"`
	Name                   string    `json:"name"`
	Slug                   string    `json:"slug"`
	Currency               string    `json:"currency"`
	InvoicePrefix          string    `json:"invoice_prefix"`
	QuotePrefix            string    `json:"quote_prefix"`
	PaymentDetailsText     string    `json:"payment_details_text"`
	TrackSerialsWarranties bool      `json:"track_serials_warranties"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
	// Role and Permissions describe the caller in this workspace, so the UI can hide actions.
	Role        string   `json:"role,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

type memberDTO struct {
	UserID   uuid.UUID `json:"user_id"`
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

type inviteDTO struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
	InvitedBy uuid.UUID `json:"invited_by"`
	CreatedAt time.Time `json:"created_at"`
	// Only returned at creation: the raw token is never stored.
	Link string `json:"link,omitempty"`
}

type listDTO[T any] struct {
	Items []T `json:"items"`
}

func toWorkspaceDTO(w domain.Workspace, role string) workspaceDTO {
	d := workspaceDTO{ID: w.ID, Name: w.Name, Slug: w.Slug, Currency: w.Currency,
		InvoicePrefix: w.InvoicePrefix, QuotePrefix: w.QuotePrefix,
		PaymentDetailsText: w.PaymentDetailsText, TrackSerialsWarranties: w.TrackSerialsWarranties,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
	if role != "" {
		d.Role = role
		for _, p := range domain.Role(role).Permissions() {
			d.Permissions = append(d.Permissions, string(p))
		}
	}
	return d
}

func toInviteDTO(i domain.Invite) inviteDTO {
	return inviteDTO{ID: i.ID, Email: i.Email, Role: string(i.Role), ExpiresAt: i.ExpiresAt,
		InvitedBy: i.InvitedBy, CreatedAt: i.CreatedAt}
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) error {
	if err := s.ping(r); err != nil {
		return errs.Internal(err)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	return nil
}

func (s *Server) getConfig(w http.ResponseWriter, _ *http.Request) error {
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, s.brand)
	return nil
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request) error {
	me, err := s.identity.GetMe(r.Context())
	if err != nil {
		return err
	}
	out := meDTO{User: userDTO{ID: me.User.ID, Email: me.User.Email, Name: me.User.Name},
		Workspaces: make([]workspaceSummaryDTO, len(me.Workspaces))}
	for i, ws := range me.Workspaces {
		out.Workspaces[i] = workspaceSummaryDTO{ID: ws.ID, Name: ws.Name, Slug: ws.Slug,
			Role: string(ws.Role), Suspended: ws.Suspended}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name     string `json:"name"`
		Slug     string `json:"slug"`
		Currency string `json:"currency"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	ws, err := s.identity.CreateWorkspace(r.Context(), domain.WorkspaceInput{Name: in.Name, Slug: in.Slug, Currency: in.Currency})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, toWorkspaceDTO(ws, string(domain.RoleOwner)))
	return nil
}

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	wsID, err := s.identity.AcceptInvite(r.Context(), in.Token)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]uuid.UUID{"workspace_id": wsID})
	return nil
}

func (s *Server) getWorkspace(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.identity.GetWorkspace(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toWorkspaceDTO(ws, reqctx.Role(r.Context())))
	return nil
}

func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name                   *string `json:"name"`
		Currency               *string `json:"currency"`
		InvoicePrefix          *string `json:"invoice_prefix"`
		QuotePrefix            *string `json:"quote_prefix"`
		PaymentDetailsText     *string `json:"payment_details_text"`
		TrackSerialsWarranties *bool   `json:"track_serials_warranties"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	ws, err := s.identity.UpdateWorkspace(r.Context(), domain.WorkspacePatch{
		Name: in.Name, Currency: in.Currency, InvoicePrefix: in.InvoicePrefix,
		QuotePrefix: in.QuotePrefix, PaymentDetailsText: in.PaymentDetailsText,
		TrackSerialsWarranties: in.TrackSerialsWarranties,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toWorkspaceDTO(ws, reqctx.Role(r.Context())))
	return nil
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request) error {
	ms, err := s.identity.ListMembers(r.Context())
	if err != nil {
		return err
	}
	out := listDTO[memberDTO]{Items: make([]memberDTO, len(ms))}
	for i, m := range ms {
		out.Items[i] = memberDTO{UserID: m.UserID, Email: m.Email, Name: m.Name, Role: string(m.Role), JoinedAt: m.JoinedAt}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) changeMemberRole(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "userId")
	if err != nil {
		return err
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.identity.ChangeRole(r.Context(), id, domain.Role(in.Role)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "userId")
	if err != nil {
		return err
	}
	if err := s.identity.RemoveMember(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listInvites(w http.ResponseWriter, r *http.Request) error {
	invs, err := s.identity.ListInvites(r.Context())
	if err != nil {
		return err
	}
	out := listDTO[inviteDTO]{Items: make([]inviteDTO, len(invs))}
	for i, v := range invs {
		out.Items[i] = toInviteDTO(v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	ci, err := s.identity.CreateInvite(r.Context(), in.Email, domain.Role(in.Role))
	if err != nil {
		return err
	}
	out := toInviteDTO(ci.Invite)
	out.Link = ci.Link
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request) error {
	id, err := pathUUID(r, "inviteId")
	if err != nil {
		return err
	}
	if err := s.identity.RevokeInvite(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
