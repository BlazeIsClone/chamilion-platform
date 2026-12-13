# 0004: Backend structure and context boundaries

Status: accepted (2026-12-13)

## Context
M0 shipped one bounded context (identity). M1 adds clients, catalog and billing, which
need each other's data and identity's permission checks. Without rules, contexts would
start importing each other's internals and querying each other's tables.

## Decision
Every bounded context in `internal/<context>/` has the same shape:

```
internal/<context>/
  <context>.go   published API: the only package other contexts may import
  domain/        entities and rules; no I/O, imports nothing from the project
  app/           use cases; defines the ports (interfaces) it needs
  infra/         pgx repositories implementing app's ports
```

- **Published API.** A context's root package exports only what others may use: types,
  constants and small functions such as `identity.Require` and the `identity.Perm*`
  permissions. `app` imports its own root, so the root can never import `app` or `infra`
  (the compiler rejects the cycle).
- **Talking to another context.** The consumer declares the interface it needs in its own
  `app` package (e.g. billing's `ClientLookup`), and `cmd/api` wires it to the provider at
  startup. A context never queries another context's tables; billing snapshots the client
  details it prints onto an invoice when the invoice is issued. Composite foreign keys
  with `tenant_id` keep cross-context references consistent in the database.
- **Supporting modules live in `platform/`**: shared infrastructure with no business rules
  (`audit`, `auth`, `brand`, `config`, `db`, `errs`, `logging`, `reqctx`). Platform
  depends on no context.
- **Adapters stay central.** `transport/http` (and later `transport/mcp`) holds the
  handlers for every context in one file per context, because the leak-coverage test walks
  the single route table. Adapters may import a context's `app` and `domain`.
- **Enforced by lint.** `.golangci.yml` uses depguard; `make lint` and CI fail on a
  violation. The rules: `domain` is pure; `app` imports no adapter or infra; `platform`
  imports no context; outside a context, only its published API may be imported
  (`transport`, `leaktest` and `testdb` are exempt as adapters and test wiring).

## Adding a context
1. Create `internal/<context>/` with the shape above.
2. In `.golangci.yml`, add the context to every rule marked "per context" and copy the
   `identity-internals` rule for it.
3. Add a leak case for each new route (`internal/leaktest/api_test.go`).

## Consequences
- depguard matches import prefixes, not patterns, so the per-context lines are a small
  manual step when adding a context.
- Copying client details onto invoices is deliberate: an issued invoice must not change
  when the client record does.
