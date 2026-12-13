# console

The workspace app for users: TanStack Start with SSR off, plus a thin BFF (decision 0006).
Self-contained: its own `package.json`, lockfile and Dockerfile, deployed on its own.

```sh
make run-console        # from the repo root: dev server on :3000 with settings from ../.env
pnpm run typecheck      # in console/
pnpm run test
pnpm run build && pnpm start   # production build, served by server.mjs
```

- `src/api/schema.ts` is generated from `../api/openapi.yaml` (`make api-client`); commit it.
  CI fails when it is stale.
- `src/server/*.server.ts` run only on the server: session cookie, CSRF check, login and the
  `/api/*` proxy. Nothing else belongs in the BFF.
- Brand: the build reads `APP_BRAND_FILE` (relative to the repo root, default
  `config/brand.json`). Its icons and logo URLs must be served by the app (dev placeholders
  are in `public/brand/`).
- Image: `docker build -f console/Dockerfile --build-context brand=<dir with brand.json> .`
  from the repo root.

Runtime settings (`APP_` prefix): `APP_API_URL`, `APP_PUBLIC_URL`, `APP_SESSION_SECRET`
(32+ characters), `APP_AUTH_MODE` (`dev` or `workos`), `APP_DEV_AUTH_SECRET` (dev),
`APP_WORKOS_CLIENT_ID` and `APP_WORKOS_API_KEY` (workos), `APP_ENV`, `PORT`.
