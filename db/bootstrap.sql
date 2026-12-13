-- Cluster-level bootstrap. Run ONCE as a superuser (local: docker-entrypoint; RDS: master user).
-- Each statement must be on its own (CREATE DATABASE cannot run inside a transaction).
-- Passwords here are for local development only. In real environments create the
-- roles with secrets from the secret store and skip this file's passwords.

-- Owner of all schema objects. Used only by migrations.
CREATE ROLE app_migrate LOGIN PASSWORD 'app_migrate' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;

-- Runtime role for cmd/api. Not an owner, subject to RLS.
CREATE ROLE app_rw LOGIN PASSWORD 'app_rw' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;

-- Platform admin role for cmd/admin. Reads across tenants; every action is audited by the binary.
CREATE ROLE app_admin LOGIN PASSWORD 'app_admin' NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS;

-- Owns the small set of SECURITY DEFINER functions that must cross tenant boundaries
-- (user upsert, workspace creation, invite acceptance). Cannot log in.
CREATE ROLE app_definer NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS;

-- Lets migrations hand function ownership to app_definer.
GRANT app_definer TO app_migrate;

CREATE DATABASE app OWNER app_migrate;
