#!/usr/bin/env bash
# Usage: migrate.sh up|down|status
# Runs goose as app_migrate against APP_MIGRATE_DATABASE_URL (from the environment or .env).
source "$(dirname "$0")/lib.sh"

cmd="${1:-}"
case "$cmd" in
  up | down | status) ;;
  *) die "usage: migrate.sh up|down|status" ;;
esac
[[ -n "${APP_MIGRATE_DATABASE_URL:-}" ]] || die "APP_MIGRATE_DATABASE_URL is not set (copy .env.example to .env)"

exec go tool goose -dir migrations postgres "$APP_MIGRATE_DATABASE_URL" "$cmd"
