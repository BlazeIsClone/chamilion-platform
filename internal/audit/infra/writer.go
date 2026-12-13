package infra

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/blazeisclone/chamilion-platform/internal/audit"
	"github.com/blazeisclone/chamilion-platform/internal/audit/infra/sqlcgen"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

// Write appends an audit entry inside tx. The tenant comes from app.tenant_id (RLS
// enforces it), the actor from the request context.
func Write(ctx context.Context, tx pgx.Tx, e audit.Entry) error {
	meta := e.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	actor := reqctx.UserID(ctx)
	actorType := "user"
	if actor == uuid.Nil {
		actorType = "system"
	}
	return sqlcgen.New(tx).InsertAudit(ctx, sqlcgen.InsertAuditParams{
		ActorType:  actorType,
		ActorID:    uuid.NullUUID{UUID: actor, Valid: actor != uuid.Nil},
		Action:     e.Action,
		TargetType: e.TargetType,
		TargetID:   e.TargetID,
		Source:     string(reqctx.SourceOf(ctx)),
		RequestID:  reqctx.RequestID(ctx),
		Metadata:   raw,
	})
}
