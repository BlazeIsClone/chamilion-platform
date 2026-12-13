# Invoice platform

Mobile-first invoicing for small businesses, with a built-in MCP server. White label: the
product name, domain and look come from a brand config file, never from code. Read
[AGENTS.md](AGENTS.md) before changing anything.

- Spec: [docs/spec.md](docs/spec.md) · Decisions: [docs/decisions/](docs/decisions/)
- Go backend at the repo root (`cmd/`, `internal/`, `migrations/`, `api/openapi.yaml`)
- Frontends, each self-contained and deployed separately: [`console/`](console/) (workspace app, M2), [`admin/`](admin/) (super admin UI, later), [`web/`](web/) (landing site, later)

## Status: M0 (foundation)
- Postgres roles: `app_migrate` (owner), `app_rw` (API, subject to RLS), `app_admin` (cross-tenant reads, audited), `app_definer` (owns the few allowlisted SECURITY DEFINER functions)
- Identity: users, workspaces, memberships, invites, roles and permissions, last-owner protection
- Every table app_rw can reach has `FORCE ROW LEVEL SECURITY`; policies fail closed when no tenant is set
- `platform/`: config, brand, request context, a single error type, slog JSON logs (request_id, workspace_id, user_id, source on every line), `WithTenantTx` / `WithUserTx`, WorkOS + dev auth
- REST: `/healthz`, `/config`, `/v1/me`, workspaces, members, invites (see `api/openapi.yaml`)
- Cross-tenant leak suite (`internal/leaktest`): schema guard, DB-level RLS probe, per-route attacks, and a coverage test that fails if any route lacks a leak case

## Prerequisites
Go 1.26+, Docker (for local Postgres and the DB tests). On WSL, enable Docker Desktop's
WSL integration for your distro.

## Run locally
```sh
cp .env.example .env
make up          # Postgres 17 + roles + database `app`
make migrate     # goose migrations as app_migrate
make run-api     # :8080, dev auth mode
```

## Tests
```sh
make test-short  # unit tests, no database
make test        # everything, incl. the leak suite (testcontainers starts Postgres)
APP_TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres make test   # reuse a server instead
```
Adding a route? Add it to `api/openapi.yaml` and add a leak case in
`internal/leaktest/api_test.go`. CI fails otherwise.

## Demo (M0)
With `make run-api` running in another terminal, on a fresh database (to reset: `docker compose down -v && make up && make migrate`):
```sh
ALICE=$(make -s devtoken AS=alice); BOB=$(make -s devtoken AS=bob); CAROL=$(make -s devtoken AS=carol)
api() { curl -s -H "Authorization: Bearer $1" -H "X-Workspace-ID: $2" -H 'Content-Type: application/json' "${@:3}"; echo; }

# alice creates a workspace and invites bob
A=$(api $ALICE "" -X POST localhost:8080/v1/workspaces -d '{"name":"PC Store","slug":"pc-store"}' | jq -r .id)
LINK=$(api $ALICE $A -X POST localhost:8080/v1/workspace/invites -d '{"email":"bob@example.test","role":"staff"}' | jq -r .link)

# bob accepts and sees the workspace
api $BOB "" -X POST localhost:8080/v1/invites/accept -d "{\"token\":\"${LINK##*/}\"}"
api $BOB "" localhost:8080/v1/me

# carol has her own workspace and can't reach alice's: 404
api $CAROL "" -X POST localhost:8080/v1/workspaces -d '{"name":"Design","slug":"design-studio"}'
api $CAROL $A localhost:8080/v1/workspace

# alice can't demote herself, the last owner: 409
ALICE_ID=$(api $ALICE "" localhost:8080/v1/me | jq -r .user.id)
api $ALICE $A -X PATCH localhost:8080/v1/workspace/members/$ALICE_ID -d '{"role":"admin"}'
```

## Branding
`config/brand.json` is the neutral development brand. A real deployment supplies its own
brand file through `APP_BRAND_FILE` (mounted or fetched at deploy time), so real brand
names never live in this repo. See [AGENTS.md](AGENTS.md) and spec §1a.
