// Package logging builds the JSON slog logger. Every record automatically carries
// request_id, workspace_id, user_id and source from the context.
package logging

import (
	"context"
	"io"
	"log/slog"

	"github.com/google/uuid"

	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(&ctxHandler{Handler: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})})
}

type ctxHandler struct{ slog.Handler }

func (h *ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	r.AddAttrs(
		slog.String("request_id", reqctx.RequestID(ctx)),
		slog.String("workspace_id", idOrEmpty(reqctx.WorkspaceID(ctx))),
		slog.String("user_id", idOrEmpty(reqctx.UserID(ctx))),
		slog.String("source", string(reqctx.SourceOf(ctx))),
	)
	return h.Handler.Handle(ctx, r)
}

func (h *ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ctxHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *ctxHandler) WithGroup(name string) slog.Handler {
	return &ctxHandler{Handler: h.Handler.WithGroup(name)}
}

func idOrEmpty(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return id.String()
}
