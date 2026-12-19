# Invoice Platform: MVP Build Spec

> The original build handout, kept in the repo as the source of truth. The brand name is removed here because the codebase is brand-neutral (section 1a). Decisions taken since are recorded in `docs/decisions/`.

## 1. Product in one paragraph

A mobile-first invoicing app for small businesses and freelancers in Sri Lanka, with a built-in MCP server so users can create and manage invoices from Claude or ChatGPT. Positioning: "the invoicing app for small SL businesses, with AI built in", not "invoicing via AI". MCP is one channel into the same product, not the product.

## 1a. White label (applies everywhere)

The codebase is brand-neutral. The product name, domain and look are configuration, so the same code can ship under different brands.

### Rules
- No brand names in code: not in Go module paths, package names, folder names, DB/schema/role names, env var prefixes, Docker images, CSS classes, test fixtures, comments or commit messages. Use neutral names (module `github.com/<org>/<repo>`, env prefix `APP_`, DB `app`).
- **Exception: "Chamilion" is the internal project and repository name, not a platform brand.** It may appear in the Go module path (`github.com/blazeisclone/chamilion-platform`) and repository metadata. It must not be used as a deployment brand or in user-facing strings, folder or package names, DB/role names or env vars. If Chamilion is ever offered as a customer-facing brand, rename the module first.
- All user-facing brand strings come from config, never string literals.
- These rules are a documented convention, not a CI check: they are written down for people and agents in `AGENTS.md` and checked in review.

### Platform branding config (one per deployment)
The repo holds one neutral development brand, `config/brand.json`. Real brand files live outside the repo and are supplied per deployment: the API reads `APP_BRAND_FILE` at startup, and each frontend build takes the same file for build-time assets (logo, PWA icons, title). The API loads the file and exposes it to the frontend via `GET /config` (or build-time env for static assets):

| Key | Used in |
|---|---|
| `product_name` | UI title, emails, PDF footer, MCP server name, OAuth consent screen |
| `app_url`, `public_invoice_url`, `api_url` | links, public invoice pages, CORS |
| `logo_url`, `favicon_url`, `pwa_icons` | UI, PWA manifest, emails |
| `theme` (primary/accent colors, font) | Tailwind CSS variables |
| `support_email`, `email_from_name`, `email_from_address` | transactional emails |
| `legal_urls` (terms, privacy) | footer, signup, OAuth consent |
| `mcp_server_name`, `mcp_server_description` | MCP server metadata shown in Claude/ChatGPT |
| `show_platform_footer` | toggles the "Sent with {product_name}" footer |

- Frontend theming uses CSS variables (shadcn tokens) fed from `theme`, so rebranding needs no code change.
- PWA manifest, email templates and PDF templates are generated from this config.

### Two layers of branding (do not mix them up)
1. **Platform brand** (white label, per deployment): the app's own name, logo, colors, domain. From config above.
2. **Workspace brand** (per tenant): the customer's business name, logo and payment details printed on THEIR invoices and public invoice pages. Stored in `workspaces`.

Customer-facing invoice PDFs and public invoice pages show the workspace brand first; the platform brand appears at most as a small, configurable footer ("Sent with {product_name}"), which can be turned off by config.

## 2. Pilot customers (design for both)

| Pilot | Needs | Main channel |
|---|---|---|
| PC parts store | Product catalog, fast quote to invoice at the counter, serial numbers and warranty per line item, partial payments | Mobile/tablet UI (staff). MCP for the owner (reports, lookups) |
| Freelance graphic designer | Services, quote to deposit to final invoice, reminders, shareable invoice link | MCP heavy, UI for review |

The core must work for both product sellers and service sellers.

## 3. MVP scope

### In scope
1. Workspaces with multiple users and roles
2. Clients
3. Items (product or service) with default price
4. ~~Quotes, convert quote to invoice in one action~~ (deferred: not in the MVP, 2026-12-13)
5. Invoices with line items and partial/deposit payments (no discounts in the MVP, 2026-12-13)
6. Payments: record manually, attach payment slip photo
7. Lines for any trade: decimal quantities with a unit, an optional invoice reference, and serial number plus warranty (months, computed expiry) as a per-workspace option (decision 0007, 2026-12-13)
8. Invoice PDF + public shareable link (random token) + WhatsApp share (`wa.me` link)
9. Dashboard: outstanding, overdue, paid this month
10. Remote MCP server (OAuth) with draft-first tools
11. Admin CLI (`cmd/admin`) + audit log. Admin UI comes later.

### Out of scope (do not build)
Tax/VAT/RAMIS compliance, discounts, quotes (deferred), accounting/ledger, inventory sync, multi-currency conversion, recurring invoices, payment gateway integration, native mobile apps, WhatsApp Business API, microservices.

## 4. Architecture overview

```
Browser (PWA)            Claude / ChatGPT
     |                          |
TanStack Start (thin BFF)       |
     |  session cookie -> token |  OAuth 2.1 token
     v                          v
   Go API  (cmd/api)  -- REST + MCP adapters --> app services --> domain
     |
  Postgres (RLS)     S3 (PDFs, slips)     River jobs (cmd/worker or in-process)

   Go Admin (cmd/admin) -- separate binary, separate DB role, CLI first
```

Rules:
- Go owns ALL business logic, tenancy, and validation.
- REST and MCP are both thin adapters over the same application services. No logic in adapters.
- The TanStack Start server layer is a pipe only (session, token forwarding, CSRF). No business logic, no DB access, no tenant checks.
- MCP traffic goes straight to Go, never through Start.

## 5. Tech stack

### Backend (Go, from scratch, no boilerplate, no ORM)
| Concern | Choice |
|---|---|
| HTTP | stdlib `net/http` (1.22+ routing) |
| DB driver | `pgx/v5` |
| Queries | plain `pgx` (SQL constants next to the repository methods, scanned into domain types; no code generation). Chosen over sqlc for readability: see decision 0003 |
| Dynamic filters | build the `WHERE` clause in Go with parameters; never interpolate values |
| Migrations | `goose` |
| Background jobs | `River` (Postgres-backed) |
| Logging | `log/slog`, JSON, structured |
| Config | env vars (`envconfig`) |
| MCP | official MCP Go SDK, Streamable HTTP transport |
| PDFs | Gotenberg (HTML/CSS templates to PDF) |
| Tests | stdlib testing + `testcontainers-go` (real Postgres) |
| API contract | OpenAPI spec, used to generate the TS client |

### Frontend
| Concern | Choice |
|---|---|
| Framework | TanStack Start, SSR off by default (selective SSR allowed for the public invoice page only) |
| Data | TanStack Query (with persistence for offline-tolerant drafts) |
| Routing | TanStack Router (file-based, type-safe search params for filters) |
| Forms | TanStack Form + Zod |
| UI | Tailwind + shadcn/ui on Base UI (`base-vega` style); links styled with `buttonVariants`, not wrapped in Button |
| API client | Generated from OpenAPI (`openapi-typescript` + `openapi-fetch`) |
| PWA | Manifest from the brand file + a small hand-written service worker (see decision 0006) |

Pin TanStack package versions exactly. Treat upgrades as planned work.

### Infra (pilot scale: ~50 customers)
- AWS: ECS Fargate (Go API, 2 tasks behind ALB), Fargate for Start BFF, RDS Postgres (small instance, automated backups + PITR), S3, CloudFront.
- No Aurora, SQS, Lambda, Kubernetes, read replicas, or caching layer for now.

## 6. Repo layout (monorepo)

The Go backend is the core of the product and lives at the repo root (one `go.mod`). The frontends sit beside it as flat, self-contained apps: no pnpm workspace, no root `package.json`. Each app has its own `package.json`, lockfile and Dockerfile, builds from its own folder and is deployed separately. Each generates its own API client from `api/openapi.yaml` (via its `gen:api` script, run by `make api-client`), so the spec, not a shared package, is the single source of truth; CI fails if a committed client is stale. `go.mod` ignores the app folders.

```
go.mod  Makefile  docker-compose.yml
api/
  openapi.yaml         # REST contract (source for the TS client)
cmd/
  api/                 # public REST + MCP
  admin/               # super admin CLI (later HTTP for admin UI)
  worker/              # River jobs (may start in-process in api)
  devtoken/            # dev-only token minter
internal/
  identity/            # users, workspaces, memberships, invites, roles
    identity.go        # published API (roles, permissions, Require)
  clients/
  catalog/             # items
  billing/             # quotes, invoices, line items, payments, numbering
    domain/            # entities, value objects, rules (no I/O)
    app/               # use cases / application services
    infra/             # pgx repositories
  files/               # S3, signed URLs
  platform/            # db tx + tenant ctx, audit, auth, errors, logging, config
  transport/
    http/              # REST handlers, middleware
    mcp/               # MCP tools -> app services
  leaktest/            # cross-tenant leak suite
migrations/            # goose
db/                    # cluster bootstrap (roles, database)
config/brand.json      # neutral development brand (real brands are supplied per deployment)
console/               # workspace app for users (TanStack Start BFF), own generated client
admin/                 # later: super admin UI
web/                   # later: public landing site (white label: copy and look from the brand config)
```

Each bounded context follows `domain / app / infra` plus a root package as its published API. Contexts talk only through published APIs and consumer-defined interfaces, never each other's tables; depguard enforces the boundaries. See `docs/decisions/0004-backend-structure.md`.

## 7. Multi-tenancy (critical, get this right first)

Model: one database, shared schema, `tenant_id` (= `workspace_id`) on every tenant-owned row.

### Resolving the tenant
- UI: active workspace comes from the session (header/claim), always validated against `memberships` on each request.
- MCP: the OAuth token is bound to `user_id + workspace_id` at consent time ("Connect Claude to <workspace>"). Tools NEVER accept a tenant/workspace id as an argument.

### Enforcement (both layers, always)
1. App layer: middleware puts tenant into `context.Context`. Every repository call goes through `platform.WithTenantTx(ctx, fn)`.
2. Postgres RLS on every tenant table (ENABLE + FORCE, policy `USING` and `WITH CHECK` on the tenant column). The implemented policy reads the tenant via `app_current_tenant()`, which treats an unset or empty setting as NULL so policies fail closed.

`WithTenantTx` opens a transaction and sets `app.tenant_id` (and `app.user_id`) with `set_config(..., true)`, local to the transaction.

### DB roles
- `app_rw`: used by `cmd/api`. Not table owner, no `BYPASSRLS`.
- `app_admin`: used by `cmd/admin`. May read across tenants. Every action audited.
- `app_migrate`: owner, used only by migrations.
- `app_definer` (added in M0): NOLOGIN, owns the few allowlisted SECURITY DEFINER functions that must cross tenants (user upsert, workspace creation, invite acceptance).

### Integrity
- Parent tables: `UNIQUE (tenant_id, id)`.
- Child FKs include tenant: `FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id)`.
- Indexes lead with `tenant_id`, e.g. `(tenant_id, status, due_date)`.

### Required test
A cross-tenant leak suite: create tenants A and B, then hit every REST endpoint and every MCP tool as A trying to read or mutate B's data. Must run in CI.

## 8. Users, roles, invites

- `memberships (user_id, workspace_id, role)`. A user can be in many workspaces; a workspace has many users.
- Roles:

| Role | Permissions |
|---|---|
| owner | everything, incl. workspace deletion, ownership transfer |
| admin | manage users, settings, payment details |
| staff | create/edit quotes and invoices, record payments |
| viewer | read only |

- Permission checks live in the app layer (`role -> []permission` map). RLS is only for tenant isolation.
- At least one owner must always exist (block removing/demoting the last owner).
- Invites: `workspace_invites` with hashed token and expiry; signup via invite auto-attaches membership.
- MCP calls go through the same permission checks. Membership is re-checked on every call so removed users lose access immediately.

## 9. Data model (initial)

All money is `bigint` in minor units (cents). Currency defaults to `LKR`. All tables have `created_at`, `updated_at`. Tenant tables have `tenant_id uuid not null`.

```
workspaces(id, name, slug, currency, invoice_prefix, quote_prefix, logo_key,
           payment_details_text, track_serials_warranties, created_at, ...)
users(id, email, name, created_at, ...)
memberships(user_id, workspace_id, role, created_at)  PK(user_id, workspace_id)
workspace_invites(id, workspace_id, email, role, token_hash, expires_at, invited_by)

workspace_counters(tenant_id, kind ['invoice'|'quote'], next_value)  PK(tenant_id, kind)

clients(id, tenant_id, name, email, phone, address, notes, archived_at)

items(id, tenant_id, kind ['product'|'service'], name, sku, description, unit,
      unit_price, default_warranty_months, tracks_serial, archived_at)

invoices(id, tenant_id, number NULL, number_seq NULL, client_id, status, currency,
         issue_date, due_date, notes, reference, bill_to_name/email/phone/address, issued_at,
         voided_at, created_by, updated_by)
  -- number assigned at issue; bill_to_* snapshotted from the client at issue

invoice_lines(id, tenant_id, invoice_id, position, item_id NULL, name, description,
              quantity numeric(10,3), unit, unit_price, serial_number,
              warranty_months NULL, warranty_expires_on NULL)
  -- name/price/unit are SNAPSHOTS, never read live from items after creation
  -- amount = round(quantity * unit_price) per line; editable only while a draft
  -- serial/warranty only while workspaces.track_serials_warranties (decision 0007)

payments(id, tenant_id, invoice_id, amount, method ['cash'|'bank_transfer'|'card'|'other'],
         paid_on, reference, created_by)
  -- slip_file_key and public_token arrive with M3; quotes and discounts are out of the MVP

status_history(id, tenant_id, entity_type, entity_id, from_status, to_status,
               actor_user_id NULL, source ['ui'|'mcp'|'system'], note, created_at)
  -- append-only

audit_log(id, actor_type ['user'|'platform_admin'], actor_id, tenant_id NULL,
          action, target_type, target_id, metadata jsonb, created_at)
  -- append-only

platform_admins(id, email, ...)   -- separate from users
```

### Statuses
- Invoice: `draft -> sent -> partially_paid -> paid`, plus `void`. "Overdue" is DERIVED (`due_date < today AND status in (sent, partially_paid)`), not stored.
- Quotes are deferred (not in the MVP).
- Lifecycle rules (editing, issuing, payments, voiding): `docs/decisions/0005-invoice-lifecycle.md`.

### Numbering
Gapless per tenant, assigned when a document is issued (leaves draft). See `docs/decisions/0001-numbering.md`. Format: `{prefix}-{zero-padded number}`, e.g. `INV-00042`.

### Totals
Computed in the domain layer from line items (total = sum of quantity x unit price; no tax or discounts in the MVP) and payments (amount_paid, balance). Never trust totals from the client or from MCP input.

## 10. MCP server

- Remote server, Streamable HTTP, mounted in `cmd/api` at `/mcp`.
- Auth: OAuth 2.1 with dynamic client registration via WorkOS AuthKit (see `docs/decisions/0002-auth-workos.md`). Do not hand-roll OAuth.
- Token bound to user + workspace. No tenant arguments in any tool.
- Rate limits per workspace and per token. Paginate all list tools (default 20, max 50).
- Every tool calls app services. Same permission checks as REST. Writes recorded with `source = 'mcp'`.

### Principles
- **Draft first.** AI creates and edits drafts. Sending and voiding need explicit approval and are annotated as destructive so clients prompt the user.
- **Chunky tools.** Accept human inputs (client name, item name) and fuzzy-match server-side. If a match is ambiguous, return candidates instead of guessing.
- **Always return a link** to the record in the UI so the user can review it.
- Use MCP tool annotations (`readOnlyHint`, `destructiveHint`) correctly.

### Initial tools
| Tool | Type | Notes |
|---|---|---|
| `search_clients` | read | fuzzy name/phone/email |
| `upsert_client` | write | create or update by id |
| `search_items` | read | products and services |
| `create_quote` | write (draft) | client by name or id, lines by item name or free text |
| `create_invoice` | write (draft) | same inputs; optional deposit percentage |
| `update_draft` | write | quotes or invoices in draft only |
| `convert_quote_to_invoice` | write (draft) | |
| `list_invoices` | read | filters: status, client, date range, overdue |
| `get_invoice` | read | includes lines, payments, balance, link |
| `send_invoice` | destructive | requires approval; returns public link + WhatsApp share URL |
| `record_payment` | destructive | amount, method, date, reference |
| `get_summary` | read | outstanding, overdue, paid this period; warranties expiring soon (workspaces that track them) |

## 11. Frontend (customer app)

- Mobile-first PWA. Design for a phone in one hand first, tablet second, desktop third.
- Bottom nav: Home (dashboard), Invoices, Clients, Catalog, More. (Quotes join when they leave the deferred list.)
- Invoice create flow: client, then lines (search items or free text), then review. Should be doable with one thumb in under a minute.
- Big tap targets, sticky primary action button, numeric keyboards for amounts.
- Drafts tolerate flaky connections (Query persistence + retry).
- Workspace switcher in More.
- Public invoice page (`/i/:token`): fast, light, works on cheap phones, good OG tags for WhatsApp previews. This is the only route allowed to use SSR.

### BFF rules (TanStack Start server functions)
- Hold the session in an httpOnly, secure, SameSite cookie. Browser never sees access tokens.
- Forward to Go with the token attached. Handle CSRF here.
- Nothing else. No business logic, no direct DB, no tenant logic.

## 12. Super admin

- Separate binary `cmd/admin`, separate DB role (`app_admin`), separate auth (`platform_admins` or Google Workspace SSO, MFA required). Customer tokens never work here.
- Pilot: CLI commands only (list workspaces, inspect workspace, suspend, revoke MCP tokens, usage stats).
- Every admin action writes to `audit_log`.
- Later: `admin/` UI, deployed separately on its own subdomain behind Cloudflare Access or an IP allowlist; impersonation is read-only by default, time-limited, audited, with a visible banner.

## 13. Cross-cutting conventions

- `platform/` provides: `WithTenantTx`, request context (request id, user id, workspace id, source), a single error type that maps to HTTP status codes and MCP tool errors, slog logger with those fields attached.
- Every log line includes `request_id`, `workspace_id`, `user_id`, `source`.
- Domain packages do no I/O and import nothing from `infra` or `transport`.
- Migrations are additive first; destructive cleanup ships in a later release.
- Background work (PDF generation, emails, reminders) runs as River jobs, never inline in requests.
- Files in S3 under `tenants/{tenant_id}/...`, served only via short-lived signed URLs.
- Public links use random tokens (>= 128 bits), never sequential ids.
- Errors from Sentry (or similar) on both frontend and backend.

## 14. Build order (milestones)

**M0: Foundation** — monorepo, Go skeleton, config, slog, `platform/` (tenant tx, errors, context), goose setup, DB roles, identity (users, workspaces, memberships), auth provider wired, RLS on first tables, cross-tenant leak test harness in CI.

**M1: Core billing** — clients, items, invoices, line items (with serial/warranty), payments, numbering, status history, totals in domain, REST endpoints + OpenAPI. (Quotes deferred.)

**M2: Customer frontend** — TanStack Start BFF, generated client, auth flow, dashboard, CRUD screens, invoice create flow, PWA setup.

**M3: Sharing and documents** — Gotenberg PDFs (River job), public invoice page, WhatsApp share link, payment slip upload.

**M4: MCP** — OAuth with WorkOS, tool set from section 10, rate limits, `source = 'mcp'` tracking, leak tests extended to every tool.

**M5: Admin and pilot hardening** — `cmd/admin` CLI, audit log, invites/roles UI, observability and alerts, backup restore test, onboarding (workspace setup, CSV import for clients and items).

Each milestone ends with: tests passing (including leak tests), a short README update, a demo path a human can click through, and its tickets closed in Linear.

Progress against these milestones is tracked in Linear (project "Invoice Platform"), the single record of what is done and what is next. This section defines the milestones; Linear tracks their status.

## 15. Open decisions

- ~~Auth provider~~ → WorkOS AuthKit (0002)
- ~~Invoice number assigned at creation or at send~~ → at issue (0001)
- Email provider for sending invoices and reminders
- AWS region
- Payment gateway (PayHere / LankaQR) for after the MVP
- First brand config to ship with for the pilots (name, domain, logo, colors). Dev uses the neutral `config/brand.json`; real brand files are supplied per deployment, not committed.

## 16. Pilot success metrics (instrument these)

- Time to create and send an invoice (UI vs MCP)
- Share of invoices created via MCP, per workspace
- Days to payment, before vs after
- Weekly active users per workspace
