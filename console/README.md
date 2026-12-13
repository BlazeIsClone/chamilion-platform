# console

The workspace app for users (TanStack Start, thin BFF). Built in M2. Self-contained: its
own `package.json`, lockfile and Dockerfile, deployed on its own.

Its API client is generated from `../api/openapi.yaml` into this app. Define a `gen:api`
script in `package.json`; `make api-client` runs it. See docs/spec.md §6 and §11.
