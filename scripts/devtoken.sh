#!/usr/bin/env bash
# Usage: devtoken.sh <user>
# Prints a dev-mode bearer token for <user>, signed with APP_DEV_AUTH_SECRET.
source "$(dirname "$0")/lib.sh"

[[ -n "${1:-}" ]] || die "usage: devtoken.sh <user>   (make devtoken AS=alice)"
exec go run ./cmd/devtoken -user "$1"
