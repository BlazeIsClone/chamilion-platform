#!/bin/sh
# docker-entrypoint-initdb.d hook: runs db/bootstrap.sql as the container superuser.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -f /bootstrap/bootstrap.sql
