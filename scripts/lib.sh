# shellcheck shell=bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# load_env reads KEY=VALUE lines from .env without evaluating them: no $ expansion,
# no command substitution, one pair of surrounding quotes stripped. Variables already
# set in the environment win, so `APP_X=... make target` overrides .env.
load_env() {
  local file="${1:-.env}" line key value
  [[ -f "$file" ]] || return 0
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" =~ ^[[:space:]]*(#|$) ]] && continue
    line="${line#export }"
    [[ "$line" == *=* ]] || continue
    key="${line%%=*}"
    key="${key//[[:space:]]/}"
    value="${line#*=}"
    if [[ "$value" =~ ^\"(.*)\"$ || "$value" =~ ^\'(.*)\'$ ]]; then
      value="${BASH_REMATCH[1]}"
    fi
    [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue
    [[ -n "${!key+x}" ]] && continue
    export "$key=$value"
  done < "$file"
}

# pnpm resolves its version from the package.json in the current directory, so callers
# cd into the app first; corepack stands in when pnpm itself is not installed.
run_pnpm() {
  if command -v pnpm >/dev/null; then pnpm "$@"; else corepack pnpm "$@"; fi
}

die() {
  echo "$(basename "$0"): $*" >&2
  exit 1
}

load_env
