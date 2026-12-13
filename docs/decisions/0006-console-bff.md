# 0006: Console app and its BFF

Status: accepted (2026-12-13)

## Context
M2 builds `console/`, the workspace app, with TanStack Start as a thin backend-for-frontend
(spec §11). The BFF must hold the session so the browser never sees a token, and must do
nothing else: no business logic, no database, no tenant logic.

## Decision
**One proxy route.** The browser calls a client generated from `api/openapi.yaml`
(`openapi-typescript` + `openapi-fetch`) at `/api/*`. One server route forwards these to
the Go API: only `v1/...` and `config` paths, only a few headers (`accept`,
`content-type`, `x-workspace-id`, `x-request-id`), and the bearer token from the
session. The browser's cookies and any `Authorization` it sends are dropped. With one
generic route, a new endpoint needs no BFF change, and the BFF has no place to put logic.

**Session.** An encrypted cookie (JWE, `A256GCM`, key derived from `APP_SESSION_SECRET`)
holds the access token and, with WorkOS, the refresh token. It is `HttpOnly`,
`SameSite=Lax` and, over HTTPS, `Secure` with the `__Host-` prefix. On a 401 the BFF
refreshes once with WorkOS and retries. There is no server-side session store.

**CSRF.** Writes (anything but GET and HEAD) to `/api/*` and `/auth/*` must come from the
same origin: `Sec-Fetch-Site: same-origin`, or an `Origin` equal to `APP_PUBLIC_URL` on
browsers without fetch metadata. SameSite=Lax is the first guard, this the second.

**Login.** `APP_AUTH_MODE=workos` uses AuthKit (authorization code with a one-time `state`
cookie). `APP_AUTH_MODE=dev` shows a "development user" form, and the BFF mints the same
HS256 token as `cmd/devtoken`. The BFF refuses dev mode in staging and production, as the
API does.

**Active workspace.** The browser keeps the chosen workspace id in `localStorage` and sends
it as `X-Workspace-ID`; the API checks membership on every request (spec §7). The BFF
forwards it without reading it. Switching workspace reloads the page, so no cached data of
the previous workspace survives.

**Rendering.** SSR is off app-wide (`defaultSsr: false`). The root `shellComponent` still
renders on the server, so the first response carries the title, brand theme and manifest.
The public invoice page (M3) will be the only server-rendered route.

**Offline tolerance.** Queries and mutations retry only when no response arrived. The
invoice editor saves its form to `localStorage` until the server has it. The service
worker (`public/sw.js`) caches hashed assets on first use and the app shell for offline
reloads, and never caches `/api` or `/auth`. `vite-plugin-pwa`, named in the spec, does
not hook into Start's separate client and server builds, so the worker is hand-written
(about 50 lines).

**Serving.** Nitro, Start's documented Node adapter, is still a release candidate. A small
`server.mjs` serves `dist/client` and hands everything else to the Start fetch handler.

## Consequences
- The WorkOS login path is written to the SDK but has only run against dev auth here. It
  needs a real AuthKit project (redirect URI `<APP_PUBLIC_URL>/auth/callback`) before the
  pilot.
- A stolen session cookie works until it expires (14 days) or the WorkOS session ends.
  There is no server-side revocation list.
- Revisit Nitro and `vite-plugin-pwa` when they have stable releases that support Start.
