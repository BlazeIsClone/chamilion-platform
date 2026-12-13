#!/usr/bin/env bash
# Fails if a denylisted brand name appears anywhere in the repo outside config/brands/.
# The denylist is NOT stored in the repo (that would itself be a violation): pass it via
# BRAND_DENYLIST, comma-separated, e.g. BRAND_DENYLIST="acme,acmecorp". In CI it comes
# from the repository variable of the same name.
set -euo pipefail

if [[ -z "${BRAND_DENYLIST:-}" ]]; then
  echo "check-brand: BRAND_DENYLIST is empty; set it (CI: repository variable BRAND_DENYLIST)" >&2
  exit 2
fi

root="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
cd "$root"

status=0
IFS=',' read -ra terms <<< "$BRAND_DENYLIST"
for term in "${terms[@]}"; do
  term="$(echo "$term" | xargs)"
  [[ -z "$term" ]] && continue
  # Tracked and untracked (non-ignored) files, excluding the brand config directory.
  if hits=$(git ls-files -co --exclude-standard -z \
      | grep -zv '^config/brands/' \
      | xargs -0 -r grep -I -i -n -F -- "$term" 2>/dev/null); then
    echo "check-brand: brand name found outside config/brands/:" >&2
    echo "$hits" | sed "s/^/  /" >&2
    status=1
  fi
  # File and directory names too.
  if names=$(git ls-files -co --exclude-standard | grep -v '^config/brands/' | grep -i -F -- "$term"); then
    echo "check-brand: brand name found in paths:" >&2
    echo "$names" | sed "s/^/  /" >&2
    status=1
  fi
done

if [[ $status -eq 0 ]]; then
  echo "check-brand: ok"
fi
exit $status
