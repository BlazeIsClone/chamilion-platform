-- name: InsertAudit :exec
INSERT INTO audit_log (actor_type, actor_id, tenant_id, action, target_type, target_id,
                       source, request_id, metadata)
VALUES (@actor_type, @actor_id, app_current_tenant(), @action, @target_type, @target_id,
        @source, @request_id, @metadata);
