-- +goose Up
-- Schema privileges. Objects are owned by app_migrate (the role running migrations).
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO app_rw, app_admin, app_definer;

-- Runtime roles get privileges per table explicitly (see each migration); no blanket defaults,
-- so a new table is invisible to app_rw until a migration grants access on purpose.
-- Role-global form on purpose: per-schema default privileges can only add, never revoke.
ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO app_admin;

-- Current tenant / user for RLS. NULLIF handles the empty string a pooled connection
-- keeps after a transaction-local set_config ends; NULL makes every policy fail closed.
-- +goose StatementBegin
CREATE FUNCTION app_current_tenant() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE
AS $$ SELECT NULLIF(current_setting('app.tenant_id', true), '')::uuid $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION app_current_user() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE
AS $$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION app_set_updated_at() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

-- Append-only guard for audit/history tables.
-- +goose StatementBegin
CREATE FUNCTION app_forbid_mutation() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION '% is append-only', TG_TABLE_NAME USING ERRCODE = 'U0004';
END
$$;
-- +goose StatementEnd

GRANT EXECUTE ON FUNCTION app_current_tenant(), app_current_user() TO app_rw, app_admin, app_definer;

-- +goose Down
DROP FUNCTION app_forbid_mutation();
DROP FUNCTION app_set_updated_at();
DROP FUNCTION app_current_user();
DROP FUNCTION app_current_tenant();
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT ON TABLES FROM app_admin;
ALTER DEFAULT PRIVILEGES GRANT EXECUTE ON FUNCTIONS TO PUBLIC;
