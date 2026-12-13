// No business logic lives here: REST and MCP must behave identically, so rules belong in app services.
package http

import (
	"net/http"

	"github.com/blazeisclone/chamilion-platform/internal/identity/app"
	"github.com/blazeisclone/chamilion-platform/internal/platform/auth"
	"github.com/blazeisclone/chamilion-platform/internal/platform/brand"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
)

type Scope int

const (
	ScopePublic Scope = iota
	ScopeUser
	ScopeTenant
)

type Route struct {
	Method  string
	Pattern string
	Scope   Scope
	Handle  func(w http.ResponseWriter, r *http.Request) error
}

type Server struct {
	identity *app.Service
	verifier auth.Verifier
	brand    brand.Brand
	ping     func(r *http.Request) error
}

func NewServer(identity *app.Service, verifier auth.Verifier, b brand.Brand, ping func(*http.Request) error) *Server {
	return &Server{identity: identity, verifier: verifier, brand: b, ping: ping}
}

// The leak-coverage test walks this table, so every route must have a cross-tenant case
// or an explicit exemption.
func (s *Server) Routes() []Route {
	return []Route{
		{"GET", "/healthz", ScopePublic, s.healthz},
		{"GET", "/config", ScopePublic, s.getConfig},

		{"GET", "/v1/me", ScopeUser, s.getMe},
		{"POST", "/v1/workspaces", ScopeUser, s.createWorkspace},
		{"POST", "/v1/invites/accept", ScopeUser, s.acceptInvite},

		{"GET", "/v1/workspace", ScopeTenant, s.getWorkspace},
		{"PATCH", "/v1/workspace", ScopeTenant, s.updateWorkspace},
		{"GET", "/v1/workspace/members", ScopeTenant, s.listMembers},
		{"PATCH", "/v1/workspace/members/{userId}", ScopeTenant, s.changeMemberRole},
		{"DELETE", "/v1/workspace/members/{userId}", ScopeTenant, s.removeMember},
		{"GET", "/v1/workspace/invites", ScopeTenant, s.listInvites},
		{"POST", "/v1/workspace/invites", ScopeTenant, s.createInvite},
		{"DELETE", "/v1/workspace/invites/{inviteId}", ScopeTenant, s.revokeInvite},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, rt := range s.Routes() {
		h := adapt(rt.Handle)
		switch rt.Scope {
		case ScopeTenant:
			h = s.authenticate(s.tenant(h))
		case ScopeUser:
			h = s.authenticate(h)
		}
		mux.Handle(rt.Method+" "+rt.Pattern, h)
	}
	mux.Handle("/", adapt(func(http.ResponseWriter, *http.Request) error {
		return errs.NotFound("route")
	}))
	return base(mux)
}

func adapt(fn func(http.ResponseWriter, *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			if err == errBadID {
				err = errs.NotFound("record")
			}
			writeError(w, r, err)
		}
	})
}
