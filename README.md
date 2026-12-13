# Invoice platform

Mobile-first invoicing for small businesses, with a built-in MCP server. White label: the
product name, domain and look come from a brand config file, never from code. Read
[AGENTS.md](AGENTS.md) before changing anything.

- Spec: [docs/spec.md](docs/spec.md) · Decisions: [docs/decisions/](docs/decisions/)
- Go backend at the repo root (`cmd/`, `internal/`, `migrations/`, `api/openapi.yaml`)
- Frontends, each self-contained and deployed separately: [`console/`](console/) (workspace app, M2), [`admin/`](admin/) (super admin UI, later), [`web/`](web/) (landing site, later)

## Status: M2 (customer frontend)
- Postgres roles: `app_migrate` (owner), `app_rw` (API, subject to RLS), `app_admin` (cross-tenant reads, audited), `app_definer` (owns the few allowlisted SECURITY DEFINER functions)
- Identity: users, workspaces, memberships, invites, roles and permissions, last-owner protection
- Every table app_rw can reach has `FORCE ROW LEVEL SECURITY`; policies fail closed when no tenant is set
- `platform/`: config, brand, request context, a single error type, slog JSON logs (request_id, workspace_id, user_id, source on every line), `WithTenantTx` / `WithUserTx`, WorkOS + dev auth
- Billing: clients, a catalog of products and services, invoices (draft, issue, void) with decimal quantities, units and an optional reference, serial numbers and warranties as a per-business option (decision 0007), payments that drive the status (decision 0005)
- REST: `/healthz`, `/config`, `/v1/me`, workspaces, members, invites, clients, items, invoices, payments (see `api/openapi.yaml`)
- Console (`console/`): mobile-first app with a thin BFF (session cookie, CSRF, one proxy route; decision 0006). Dashboard, invoices (client → lines → review in one flow, drafts autosaved on the device), payments, clients, catalog, business settings, workspace switcher, invite links, PWA manifest and service worker
- Cross-tenant leak suite (`internal/leaktest`): schema guard, DB-level RLS probe, per-route attacks, and a coverage test that fails if any route lacks a leak case

## Prerequisites
Go 1.26+, Node 24 with corepack (for `console/`), Docker (for local Postgres and the DB
tests). On WSL, enable Docker Desktop's
WSL integration for your distro.

## Run locally
```sh
cp .env.example .env
make up          # Postgres 17 + roles + database `app`
make migrate     # goose migrations as app_migrate
make run-api     # :8080, dev auth mode
make run-console # :3000 in another terminal; open http://localhost:3000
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

## Demo (M1)
Continuing in the same shell: bob (staff) bills a customer, alice records the payment.
Amounts are minor units, so `2500000` is 25,000.00.
```sh
# this shop sells hardware, so alice (owner) turns on serial numbers and warranties
api $ALICE $A -X PATCH localhost:8080/v1/workspace -d '{"track_serials_warranties":true}' | jq .track_serials_warranties
C=$(api $BOB $A -X POST localhost:8080/v1/clients -d '{"name":"Nimal Perera","phone":"+94 77 123 4567"}' | jq -r .id)
I=$(api $BOB $A -X POST localhost:8080/v1/items -d '{"kind":"product","name":"1TB SSD","unit_price":2500000,"default_warranty_months":12}' | jq -r .id)

# a draft: the SSD line takes its price and warranty from the catalog
INV=$(api $BOB $A -X POST localhost:8080/v1/invoices -d "{\"client_id\":\"$C\",\"lines\":[{\"item_id\":\"$I\",\"quantity\":2,\"serial_number\":\"S3Z9NB0K\"},{\"name\":\"Installation\",\"quantity\":1.5,\"unit\":\"hrs\",\"unit_price\":250000}],\"reference\":\"PO-1182\"}" | jq -r .id)

# issue: number INV-00001 (the workspace prefix), bill-to snapshot, warranty expiry
api $BOB $A -X POST localhost:8080/v1/invoices/$INV/issue | jq '{number, status, total, lines: [.lines[] | {name, amount, warranty_expires_on}]}'

# issued invoices are locked: 409
api $BOB $A -X PUT localhost:8080/v1/invoices/$INV -d '{"notes":"changed"}'

# more than the balance is refused (409); a part payment, then the rest
api $ALICE $A -X POST localhost:8080/v1/invoices/$INV/payments -d '{"amount":9999999,"method":"cash"}'
api $ALICE $A -X POST localhost:8080/v1/invoices/$INV/payments -d '{"amount":2000000,"method":"cash"}' | jq '{status, paid, balance}'
api $ALICE $A -X POST localhost:8080/v1/invoices/$INV/payments -d '{"amount":3375000,"method":"bank_transfer","reference":"TRX-1"}' | jq '{status, paid, balance}'
```

## Demo (M2)
With `make run-api` and `make run-console` running, open http://localhost:3000 (a phone-sized
window shows the intended layout):
1. Sign in as any development user, e.g. `maya`, and create a business.
2. In Business settings, set an invoice prefix and payment details. Serial numbers and
   warranties stay off unless you tick them.
3. Catalog → New item: a service priced per `hr`.
4. Home → New invoice: add a new client, add the item with quantity `1.5`, add a custom
   line, give a reference such as a PO number, review, Issue. The number, bill-to and the
   rounded line amounts appear.
5. Record a part payment: the invoice shows "Part paid" and Home shows the outstanding balance.
6. Sign in as someone else in a private window: they see only their own workspaces.

## Branding
`config/brand.json` is the neutral development brand. A real deployment supplies its own
brand file through `APP_BRAND_FILE` (mounted or fetched at deploy time), so real brand
names never live in this repo. See [AGENTS.md](AGENTS.md) and spec §1a.
