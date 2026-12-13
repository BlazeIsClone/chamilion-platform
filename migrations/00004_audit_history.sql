-- +goose Up
-- Append-only. No FK on tenant_id: audit entries outlive the workspace they describe.
CREATE TABLE audit_log (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  actor_type  text NOT NULL CHECK (actor_type IN ('user', 'platform_admin', 'system')),
  actor_id    uuid,
  tenant_id   uuid,
  action      text NOT NULL CHECK (action ~ '^[a-z_]+\.[a-z_.]+$'),
  target_type text NOT NULL,
  target_id   text NOT NULL,
  source      text NOT NULL CHECK (source IN ('ui', 'mcp', 'system', 'admin')),
  request_id  text NOT NULL DEFAULT '',
  metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_tenant_idx ON audit_log (tenant_id, created_at DESC);
CREATE INDEX audit_log_target_idx ON audit_log (tenant_id, target_type, target_id);
CREATE TRIGGER audit_log_append_only BEFORE UPDATE OR DELETE ON audit_log
  FOR EACH ROW EXECUTE FUNCTION app_forbid_mutation();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
  FOR EACH STATEMENT EXECUTE FUNCTION app_forbid_mutation();

CREATE TABLE status_history (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id     uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  entity_type   text NOT NULL CHECK (entity_type IN ('quote', 'invoice')),
  entity_id     uuid NOT NULL,
  from_status   text,
  to_status     text NOT NULL,
  actor_user_id uuid REFERENCES users (id),
  source        text NOT NULL CHECK (source IN ('ui', 'mcp', 'system')),
  note          text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX status_history_entity_idx ON status_history (tenant_id, entity_type, entity_id, created_at);
CREATE TRIGGER status_history_append_only BEFORE UPDATE OR DELETE ON status_history
  FOR EACH ROW EXECUTE FUNCTION app_forbid_mutation();

GRANT SELECT, INSERT ON audit_log, status_history TO app_rw;
GRANT INSERT ON audit_log TO app_admin, app_definer;

ALTER TABLE audit_log ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_log FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_log
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

ALTER TABLE status_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE status_history FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON status_history
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE status_history;
DROP TABLE audit_log;
