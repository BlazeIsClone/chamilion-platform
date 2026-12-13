package reqctx

import (
	"context"

	"github.com/google/uuid"
)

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

// Only call after membership has been validated: RLS trusts this workspace id.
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

func UserID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(keyUserID).(uuid.UUID)
	return v
}

func WorkspaceID(ctx context.Context) uuid.UUID {
	v, _ := ctx.Value(keyWorkspaceID).(uuid.UUID)
	return v
}

func Role(ctx context.Context) string {
	v, _ := ctx.Value(keyRole).(string)
	return v
}

func SourceOf(ctx context.Context) Source {
	if v, ok := ctx.Value(keySource).(Source); ok {
		return v
	}
	return SourceSystem
}
