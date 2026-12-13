# 0002: WorkOS AuthKit for user login and MCP OAuth

Status: accepted (M0). User auth wired in M0; MCP OAuth in M4.

## Decision
- WorkOS AuthKit is the identity provider. It supports OAuth 2.1 with dynamic client
  registration, which MCP clients (Claude, ChatGPT) require. We never hand-roll OAuth.
- The Go API only verifies tokens (`internal/platform/auth`): RS256 against the WorkOS JWKS
  for `APP_WORKOS_CLIENT_ID`, optional issuer check via `APP_WORKOS_ISSUER`. AuthKit access
  tokens carry no email, so the user's profile is fetched from the User Management API the
  first time a subject is seen, and a local `users` row is created (`app_upsert_user`).
- Authorization (workspaces, roles) is ours, not WorkOS's: memberships live in Postgres and
  are re-checked on every request.
- Dev mode (`APP_AUTH_MODE=dev`) verifies HS256 tokens from `cmd/devtoken`. Config refuses
  it when `APP_ENV` is `staging` or `production`.

## M4 follow-up
MCP tokens must be bound to user + workspace at consent time. Plan: a consent step in our
app ("Connect <client> to <workspace>") records the grant (client id, user, workspace) in a
tenant-scoped table; the MCP adapter resolves the workspace from that grant, never from tool
arguments. Revocation (`cmd/admin`, UI) deletes the grant.
