#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

if [[ "${1:-}" == "--short" ]]; then
  shift
  exec go test -short "$@" ./...
fi

if [[ -z "${APP_TEST_DATABASE_URL:-}" ]] && ! docker info >/dev/null 2>&1; then
  die "Docker is not reachable and APP_TEST_DATABASE_URL is not set.
  Start Docker (WSL: Docker Desktop > Settings > Resources > WSL Integration),
  or point APP_TEST_DATABASE_URL at a Postgres superuser URL, or run 'make test-short'."
fi
exec go test -race -count=1 "$@" ./...
