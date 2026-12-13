# 0003: Plain pgx instead of sqlc

Status: accepted (2026-12-13)

## Context
The spec chose sqlc: SQL in `queries/*.sql`, Go generated into each context's
`infra/sqlcgen`. After M0 the backend had 18 queries in two contexts.

## Decision
Use plain pgx. Each repository method in `infra` holds its SQL in a constant right above
it and scans rows straight into domain types. Lists use `pgx.CollectRows`. Short queries
use `$1` parameters; queries with several use `pgx.NamedArgs`.

## Why
- Easier to read and maintain: the SQL and the code that runs it are in one place, with
  no generated layer, no second set of row types, no extra build step or drift check.
- Dynamic list queries (invoice filters, sorting) are ordinary Go instead of
  `sqlc.narg` and `coalesce` tricks.
- What sqlc catches at generate time (wrong columns or types) the integration suite
  catches anyway: every route runs against real Postgres in `make test` and CI.

## Consequences
- Query mistakes surface in tests, not at generation time. Every repository method must
  be exercised by an integration test.
- Scan order must match the SELECT list. Keep column lists next to their scan code (see
  `workspaceColumns` and `scanWorkspace` in `identity/infra`) and never `SELECT *`.
- Never build SQL by interpolating values; dynamic `WHERE` clauses add parameters.
