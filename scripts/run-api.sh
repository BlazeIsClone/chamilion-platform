#!/usr/bin/env bash
# Runs the API with settings from the environment and .env (environment wins).
source "$(dirname "$0")/lib.sh"

exec go run ./cmd/api "$@"
