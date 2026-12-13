-- +goose Up
CREATE TABLE users (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  auth_subject  text NOT NULL UNIQUE,
  email         text NOT NULL CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 320),
  name          text NOT NULL DEFAULT '' CHECK (length(name) <= 200),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX users_email_idx ON users (email);
CREATE TRIGGER users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

CREATE TABLE workspaces (
  id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name                 text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  slug                 text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
  currency             char(3) NOT NULL DEFAULT 'LKR' CHECK (currency ~ '^[A-Z]{3}$'),
  invoice_prefix       text NOT NULL DEFAULT 'INV' CHECK (invoice_prefix ~ '^[A-Z0-9-]{1,10}$'),
  quote_prefix         text NOT NULL DEFAULT 'QUO' CHECK (quote_prefix ~ '^[A-Z0-9-]{1,10}$'),
  logo_key             text,
  payment_details_text text NOT NULL DEFAULT '' CHECK (length(payment_details_text) <= 2000),
  -- Serial numbers and warranties on invoice lines are opt-in (decision 0007).
  track_serials_warranties boolean NOT NULL DEFAULT false,
  suspended_at         timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER workspaces_updated_at BEFORE UPDATE ON workspaces FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

CREATE TABLE memberships (
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  role         text NOT NULL CHECK (role IN ('owner', 'admin', 'staff', 'viewer')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, workspace_id)
);
CREATE INDEX memberships_workspace_idx ON memberships (workspace_id, role);
CREATE TRIGGER memberships_updated_at BEFORE UPDATE ON memberships FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

-- Platform admins are a separate identity space from customer users. app_rw has no access.
CREATE TABLE platform_admins (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email      text NOT NULL UNIQUE CHECK (email = lower(email)),
  name       text NOT NULL DEFAULT '',
  disabled_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER platform_admins_updated_at BEFORE UPDATE ON platform_admins FOR EACH ROW EXECUTE FUNCTION app_set_updated_at();

GRANT SELECT, UPDATE ON users TO app_rw;                 -- inserts go through app_upsert_user()
GRANT SELECT, UPDATE ON workspaces TO app_rw;            -- inserts go through app_create_workspace()
GRANT SELECT, INSERT, UPDATE, DELETE ON memberships TO app_rw;
GRANT SELECT, INSERT, UPDATE ON users, workspaces, memberships TO app_definer;

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
-- A user sees themself, plus the members of the active workspace.
CREATE POLICY users_select ON users FOR SELECT
  USING (id = app_current_user()
         OR id IN (SELECT m.user_id FROM memberships m WHERE m.workspace_id = app_current_tenant()));
CREATE POLICY users_update_self ON users FOR UPDATE
  USING (id = app_current_user()) WITH CHECK (id = app_current_user());

ALTER TABLE workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE workspaces FORCE ROW LEVEL SECURITY;
-- The active workspace, plus any workspace the current user belongs to (workspace switcher).
CREATE POLICY workspaces_select ON workspaces FOR SELECT
  USING (id = app_current_tenant()
         OR id IN (SELECT m.workspace_id FROM memberships m WHERE m.user_id = app_current_user()));
CREATE POLICY workspaces_update ON workspaces FOR UPDATE
  USING (id = app_current_tenant()) WITH CHECK (id = app_current_tenant());

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE memberships FORCE ROW LEVEL SECURITY;
-- Reading: rows of the active workspace, or the current user's own rows (to list workspaces).
CREATE POLICY memberships_select ON memberships FOR SELECT
  USING (workspace_id = app_current_tenant() OR user_id = app_current_user());
-- Writing: only within the active workspace.
CREATE POLICY memberships_insert ON memberships FOR INSERT
  WITH CHECK (workspace_id = app_current_tenant());
CREATE POLICY memberships_update ON memberships FOR UPDATE
  USING (workspace_id = app_current_tenant()) WITH CHECK (workspace_id = app_current_tenant());
CREATE POLICY memberships_delete ON memberships FOR DELETE
  USING (workspace_id = app_current_tenant());

ALTER TABLE platform_admins ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_admins FORCE ROW LEVEL SECURITY;
REVOKE ALL ON platform_admins FROM app_rw;

-- +goose Down
-- One statement: the RLS policies on users and workspaces reference memberships, so
-- separate drops fail in any order.
DROP TABLE platform_admins, memberships, workspaces, users;
