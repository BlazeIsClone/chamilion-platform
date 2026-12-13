#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

[[ -n "${1:-}" ]] || die "usage: devtoken.sh <user>   (make devtoken AS=alice)"
exec go run ./cmd/devtoken -user "$1"
