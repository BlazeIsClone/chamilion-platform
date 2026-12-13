#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

cd console
[[ -d node_modules ]] || run_pnpm install --frozen-lockfile
run_pnpm dev
