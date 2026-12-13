-- Cluster-level bootstrap. Run ONCE as a superuser (local: docker-entrypoint; RDS: master user).
-- Each statement must be on its own (CREATE DATABASE cannot run inside a transaction).
-- Passwords here are for local development only. In real environments create the
-- roles with secrets from the secret store and skip this file's passwords.

CREATE ROLE app_migrate LOGIN PASSWORD 'app_migrate' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;

CREATE ROLE app_rw LOGIN PASSWORD 'app_rw' NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;

CREATE ROLE app_admin LOGIN PASSWORD 'app_admin' NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS;

CREATE ROLE app_definer NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE BYPASSRLS;

-- Lets migrations hand function ownership to app_definer.
GRANT app_definer TO app_migrate;

CREATE DATABASE app OWNER app_migrate;
