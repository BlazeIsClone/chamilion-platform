#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

exec go run ./cmd/api "$@"
