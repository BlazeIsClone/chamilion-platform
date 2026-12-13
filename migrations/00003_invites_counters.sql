-- +goose Up
CREATE TABLE workspace_invites (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  email        text NOT NULL CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 320),
  -- Owners are never invited; ownership is transferred explicitly.
  role         text NOT NULL CHECK (role IN ('admin', 'staff', 'viewer')),
  token_hash   bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
  expires_at   timestamptz NOT NULL,
  invited_by   uuid NOT NULL REFERENCES users (id),
  accepted_at  timestamptz,
  accepted_by  uuid REFERENCES users (id),
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (workspace_id, id)
);
-- At most one open invite per email per workspace.
CREATE UNIQUE INDEX workspace_invites_open_email_idx ON workspace_invites (workspace_id, email)
  WHERE accepted_at IS NULL AND revoked_at IS NULL;
CREATE INDEX workspace_invites_workspace_idx ON workspace_invites (workspace_id, created_at DESC);
CREATE TRIGGER workspace_invites_updated_at BEFORE UPDATE ON workspace_invites FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

-- Gapless per-tenant document numbering. See docs/decisions/0001-numbering.md.
CREATE TABLE workspace_counters (
  tenant_id  uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  kind       text NOT NULL CHECK (kind IN ('invoice', 'quote')),
  next_value bigint NOT NULL DEFAULT 1 CHECK (next_value > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, kind)
);
CREATE TRIGGER workspace_counters_updated_at BEFORE UPDATE ON workspace_counters FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

GRANT SELECT, INSERT, UPDATE ON workspace_invites TO app_rw;
GRANT SELECT, UPDATE ON workspace_counters TO app_rw;  -- rows are created with the workspace
GRANT SELECT, UPDATE ON workspace_invites TO app_definer;
GRANT INSERT ON workspace_counters TO app_definer;

ALTER TABLE workspace_invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace_invites FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workspace_invites
  USING (workspace_id = app_current_tenant()) WITH CHECK (workspace_id = app_current_tenant());

ALTER TABLE workspace_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspace_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workspace_counters
  USING (tenant_id = app_current_tenant()) WITH CHECK (tenant_id = app_current_tenant());

-- +goose Down
DROP TABLE workspace_counters;
DROP TABLE workspace_invites;
