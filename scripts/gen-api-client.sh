#!/usr/bin/env bash
# Each app picks its own generator through its `gen:api` script. --check lets CI catch a
# committed client that is stale against api/openapi.yaml.
source "$(dirname "$0")/lib.sh"

APPS=(web console admin)

check=false
if [[ "${1:-}" == "--check" ]]; then
  check=true
  shift
fi

targets=("$@")
if [[ ${#targets[@]} -eq 0 ]]; then
  for app in "${APPS[@]}"; do
    [[ -f "$app/package.json" ]] && targets+=("$app")
  done
  if [[ ${#targets[@]} -eq 0 ]]; then
    echo "gen-api-client: no frontend app has a package.json yet; nothing to do"
    exit 0
  fi
fi

for app in "${targets[@]}"; do
  [[ " ${APPS[*]} " == *" $app "* ]] || die "unknown app '$app' (one of: ${APPS[*]})"
  [[ -f "$app/package.json" ]] || die "$app has no package.json yet"
  echo "==> $app: pnpm run gen:api"
  (cd "$app" && { [[ -d node_modules ]] || run_pnpm install --frozen-lockfile; } && run_pnpm run gen:api)
  if $check && [[ -n "$(git status --porcelain -- "$app")" ]]; then
    git status --short -- "$app" >&2
    die "$app: generated API client is stale; run 'make api-client' and commit"
  fi
done
