// Package http is the REST adapter: it decodes requests, calls app services and encodes
// responses. No business logic lives here.
package http

import (
	"net/http"

	"github.com/blazeisclone/chamilion-platform/internal/identity/app"
	"github.com/blazeisclone/chamilion-platform/internal/platform/auth"
	"github.com/blazeisclone/chamilion-platform/internal/platform/brand"
	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
)

// Scope is the authentication level a route needs.
type Scope int

const (
	ScopePublic Scope = iota // no auth
	ScopeUser                // authenticated user, no workspace
	ScopeTenant              // authenticated user + validated active workspace
)

type Route struct {
	Method  string
	Pattern string // net/http 1.22 pattern path, e.g. /v1/workspace/members/{userId}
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

// Routes is the single source of truth for the REST surface. The leak-coverage test
// walks it, so every route must have a cross-tenant case or an explicit exemption.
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
		var h http.Handler = adapt(rt.Handle)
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
