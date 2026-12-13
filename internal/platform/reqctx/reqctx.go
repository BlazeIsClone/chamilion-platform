// Package reqctx carries per-request identity (request id, user, workspace, role, source)
// through context.Context. Values are set by transport middleware and read by app services,
// repositories (via db.WithTenantTx) and the logger.
package reqctx

import (
	"context"

	"github.com/google/uuid"
)

// Source identifies the channel a request came through. It is recorded on writes.
type Source string

const (
	SourceUI     Source = "ui"
	SourceMCP    Source = "mcp"
	SourceSystem Source = "system"
)

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyUserID
	keyWorkspaceID
	keyRole
	keySource
)

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, keyRequestID, id)
}

func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, keyUserID, id)
}

// WithWorkspace sets the active (already membership-validated) workspace and the caller's role in it.
func WithWorkspace(ctx context.Context, id uuid.UUID, role string) context.Context {
	ctx = context.WithValue(ctx, keyWorkspaceID, id)
	return context.WithValue(ctx, keyRole, role)
}

func WithSource(ctx context.Context, s Source) context.Context {
	return context.WithValue(ctx, keySource, s)
}

func RequestID(ctx context.Context) string {
	v, _ := ctx.Value(keyRequestID).(string)
	return v
}

// UserID returns the authenticated user, or uuid.Nil.
func UserID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(keyUserID).(uuid.UUID)
	return v
}

// WorkspaceID returns the active tenant, or uuid.Nil.
func WorkspaceID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(keyWorkspaceID).(uuid.UUID)
	return v
}

// Role returns the caller's role in the active workspace, or "".
func Role(ctx context.Context) string {
	v, _ := ctx.Value(keyRole).(string)
	return v
}

// Source defaults to SourceSystem when unset.
func SourceOf(ctx context.Context) Source {
	if v, ok := ctx.Value(keySource).(Source); ok {
		return v
	}
	return SourceSystem
}
