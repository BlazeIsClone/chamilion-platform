# AGENTS.md

Rules for anyone changing this repo, people and coding agents alike. `docs/spec.md` is the
source of truth; this file is the short version of what must not be broken. When the two
disagree, the spec wins and this file should be fixed.

## Layout
- Go backend at the root: `cmd/`, `internal/`, `migrations/` (goose),
  `api/openapi.yaml`. Bounded contexts in `internal/` follow `domain / app / infra`
  plus a root package that is their published API (see decision 0004).
- Frontends are flat, self-contained apps: `console/` (workspace app), `admin/` (super admin
  UI), `web/` (landing site). No pnpm workspace, no root `package.json`. Each app has its own
  lockfile and Dockerfile, deploys on its own, and generates its own API client from
  `api/openapi.yaml` (`make api-client`).
- Multi-step tooling lives in `scripts/`; the Makefile and CI call those scripts. Run
  `make` to list targets.

## White label
The same code ships under different brands, so the codebase stays brand-neutral. Nothing
checks this automatically: follow it and catch it in review.
- No product or brand names in code, comments, tests, fixtures, folder or package names,
  DB/role names, env vars, Docker images, CSS classes or commit messages. Use neutral names
  (env prefix `APP_`, database `app`).
- User-facing brand strings come from the brand config, never from string literals.
- `config/brand.json` is the only brand file in the repo: a neutral development brand.
  Real brand files are supplied per deployment (`APP_BRAND_FILE` for the API; the same
  file at build time for frontend assets) and are never committed.
- Exception: "Chamilion" is the internal project and repository name, not a brand. It may
  appear in the Go module path and repository metadata only.
- Two layers, do not mix them up: the **platform brand** (the app's own name and look, from
  the brand config) and the **workspace brand** (each customer's business details on their
  invoices, stored in `workspaces`).

## Tenancy (never weaken)
- Every tenant-owned table has `tenant_id`, `ENABLE` + `FORCE ROW LEVEL SECURITY`, and
  policies that fail closed when no tenant is set. The schema guard test fails otherwise.
- Tenant data is reached only through `WithTenantTx` / `WithUserTx`. The API connects as
  `app_rw`, which is subject to RLS.
- Crossing tenants is allowed only in the allowlisted `SECURITY DEFINER` functions owned
  by `app_definer`. They derive the acting user from `app.user_id`, never from an argument.
- MCP tools and API handlers never accept a tenant or workspace id as an argument; the
  workspace comes from the session or token and is checked against `memberships`.
- Adding a route: add it to `api/openapi.yaml` and add a leak case in
  `internal/leaktest/api_test.go`. Tests fail otherwise.
- The frontend BFF holds the session and forwards requests. No business logic, no DB
  access, no tenant logic. In `console/` that is one proxy route (decision 0006): a new
  API endpoint needs no BFF change.

## Go conventions and known traps
- Context boundaries (decision 0004, enforced by depguard in `make lint`): `domain` is pure
  and imports nothing from the project; `app` imports no `infra` or `transport`; `platform`
  imports no context; another context is used only through its root package
  (`identity.Require`, `identity.PermBillingWrite`), never its `domain`, `app` or `infra`,
  and never its tables. Adding a context means updating the "per context" lines in
  `.golangci.yml`.
- Return errors with `errs.Normalize(err)`, not `errs.From(err)`: `From` returns `*Error`,
  and a nil `*Error` returned as `error` is not nil. Use `From` only to inspect `Kind`.
- Migrations run as `app_migrate`. Giving an object to another owner (`ALTER ... OWNER TO
  app_definer`) needs that role to hold `CREATE` on the schema: grant it for the statement
  and revoke it straight after.
- Database access is plain pgx in each context's `infra` package: the SQL sits in a
  constant right above the method that runs it, and rows are scanned straight into domain
  types. Use `$1` parameters for short queries and `pgx.NamedArgs` (`@name`) when there
  are several. Select explicit columns, never `*`. Tenant-owned queries also filter on
  `app_current_tenant()`; RLS is the second guard, not the only one.
- Until the first production release, change the migration that created a table instead
  of adding a new one, and rebuild local databases (`goose reset`, then `make migrate`).
  After that release, migrations are additive first; destructive cleanup ships in a later
  release.

## Comments: explain why, not what
Code says what it does; a comment is only for what the code cannot say. Applies to Go,
SQL, shell and config files alike.
- **Keep or write a comment** for: the reason behind a non-obvious choice, a security or
  tenancy constraint, an invariant a future change could break, a workaround for a tool or
  platform quirk, or a magic value (e.g. a SQLSTATE code).
- **Don't write** comments that restate the code or the name (`// GetUser gets a user`),
  narrate steps, divide sections (`// ---- users ----`), list a field's obvious values, or
  repeat what docs/spec.md or this file already say.
- No doc comment is required on exported identifiers. Add one only when it carries a why
  or a contract the signature can't express.
- Directives are not comments and stay: `//go:embed`, `//nolint:<linter> // <reason>`,
  `-- +goose ...`, `# shellcheck ...`.
- When code changes, delete or update the comments next to it; a stale comment is worse
  than none.

## Progress lives in Linear
`docs/spec.md` says what we build; Linear (project "Invoice Platform", team `BLA`) is the
only record of how far along it is. The milestones there match spec section 14. Read and
update it through the Linear MCP server.
- Before starting work, find its ticket or create one. Move it to In Progress when you
  start and to Done when the change is merged. Put the ticket id (`BLA-123`) in the
  branch name and the commit message.
- Write tickets, milestones and status updates for a product manager: plain words, what
  a customer can now do, no jargon. Technical detail (files, commits, decisions) goes in
  a collapsed "Agent notes" section at the end.
- Work that comes up mid-task and is not done gets its own ticket, not a TODO comment.
- When a milestone finishes, post a short project update in Linear.

## Before you finish
```sh
make lint   # gofmt, go vet, golangci-lint (same as CI)
make test   # everything incl. the cross-tenant leak suite (needs Docker)
# when console/ changed, in console/:
pnpm run typecheck && pnpm run test && pnpm run build
```
Set `APP_TEST_LOG=1` to see server logs while debugging tests.

## Commits
Commits are authored by the repository owner's own git identity: no co-author or tool
attribution trailers. Keep brand names out of commit messages.
