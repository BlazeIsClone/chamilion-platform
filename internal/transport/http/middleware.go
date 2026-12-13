package http

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/platform/errs"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

// WorkspaceHeader selects the active workspace. It is always re-validated against memberships.
const WorkspaceHeader = "X-Workspace-ID"

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// base: request id, source, access log, panic recovery. Applied to every route.
func base(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !requestIDRe.MatchString(id) {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", id)
		ctx := reqctx.WithRequestID(r.Context(), id)
		ctx = reqctx.WithSource(ctx, reqctx.SourceUI)
		// Downstream middleware enriches ctx; the access log reads the final request.
		holder := &ctxHolder{ctx: ctx}
		ctx = context.WithValue(ctx, holderKey{}, holder)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(holder.ctx, "panic", "panic", p, "stack", string(debug.Stack()))
				writeError(rec, r, errs.Internal(nil))
			}
			slog.InfoContext(holder.ctx, "http request", "method", r.Method, "path", r.URL.Path,
				"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r.WithContext(ctx))
	})
}

type holderKey struct{}
type ctxHolder struct{ ctx context.Context }

func setCtx(r *http.Request, ctx context.Context) *http.Request {
	if h, ok := ctx.Value(holderKey{}).(*ctxHolder); ok {
		h.ctx = ctx
	}
	return r.WithContext(ctx)
}

// authenticate verifies the bearer token and resolves (or creates) the local user.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || raw == "" {
			writeError(w, r, errs.Unauthenticated("missing bearer token"))
			return
		}
		id, err := s.verifier.Verify(r.Context(), raw)
		if err != nil {
			writeError(w, r, errs.Unauthenticated("invalid or expired token"))
			return
		}
		userID, err := s.identity.ResolveUser(r.Context(), id)
		if err != nil {
			writeError(w, r, err)
			return
		}
		next.ServeHTTP(w, setCtx(r, reqctx.WithUserID(r.Context(), userID)))
	})
}

// tenant resolves the active workspace from the header and checks membership on every request.
func (s *Server) tenant(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wsID, err := uuid.Parse(r.Header.Get(WorkspaceHeader))
		if err != nil {
			writeError(w, r, errs.NotFound("workspace"))
			return
		}
		role, err := s.identity.ResolveMembership(r.Context(), wsID)
		if err != nil {
			writeError(w, r, err)
			return
		}
		next.ServeHTTP(w, setCtx(r, reqctx.WithWorkspace(r.Context(), wsID, string(role))))
	})
}

func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, errBadID
	}
	return id, nil
}
