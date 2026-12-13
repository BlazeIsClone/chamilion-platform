// Package infra writes audit entries with plain pgx.
package infra

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/blazeisclone/chamilion-platform/internal/audit"
	"github.com/blazeisclone/chamilion-platform/internal/platform/reqctx"
)

const insertAuditSQL = `
INSERT INTO audit_log (actor_type, actor_id, tenant_id, action, target_type, target_id,
                       source, request_id, metadata)
VALUES (@actor_type, @actor_id, app_current_tenant(), @action, @target_type, @target_id,
        @source, @request_id, @metadata)`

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
	// No user in the context means the system acted (e.g. a background job).
	actorType := "system"
	var actorID *uuid.UUID // NULL for system actions
	if id := reqctx.UserID(ctx); id != uuid.Nil {
		actorType, actorID = "user", &id
	}
	_, err = tx.Exec(ctx, insertAuditSQL, pgx.NamedArgs{
		"actor_type": actorType, "actor_id": actorID, "action": e.Action,
		"target_type": e.TargetType, "target_id": e.TargetID,
		"source": string(reqctx.SourceOf(ctx)), "request_id": reqctx.RequestID(ctx),
		"metadata": raw,
	})
	return err
}
