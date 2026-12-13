export type AuthMode = 'dev' | 'workos'

export type Env = {
  env: string
  apiURL: string
  publicURL: string
  sessionSecret: string
  authMode: AuthMode
  devAuthSecret: string
  workosClientID: string
  workosAPIKey: string
}

function required(name: string): string {
  const v = process.env[name]
  if (!v) throw new Error(`${name} is required`)
  return v
}

// Read per request, never at module scope, so a missing variable fails the request that
// needs it with a clear message instead of crashing the build.
export function env(): Env {
  const e: Env = {
    env: process.env.APP_ENV ?? 'development',
    apiURL: (process.env.APP_API_URL ?? 'http://localhost:8080').replace(/\/$/, ''),
    publicURL: (process.env.APP_PUBLIC_URL ?? 'http://localhost:3000').replace(/\/$/, ''),
    sessionSecret: required('APP_SESSION_SECRET'),
    authMode: (process.env.APP_AUTH_MODE ?? 'workos') as AuthMode,
    devAuthSecret: process.env.APP_DEV_AUTH_SECRET ?? '',
    workosClientID: process.env.APP_WORKOS_CLIENT_ID ?? '',
    workosAPIKey: process.env.APP_WORKOS_API_KEY ?? '',
  }
  if (e.sessionSecret.length < 32) throw new Error('APP_SESSION_SECRET must be at least 32 characters')
  if (e.authMode === 'dev') {
    if (e.env === 'production' || e.env === 'staging') throw new Error(`APP_AUTH_MODE=dev is not allowed when APP_ENV=${e.env}`)
    if (e.devAuthSecret.length < 16) throw new Error('APP_DEV_AUTH_SECRET must be at least 16 characters in dev auth mode')
  } else if (e.authMode === 'workos') {
    if (!e.workosClientID || !e.workosAPIKey) throw new Error('APP_WORKOS_CLIENT_ID and APP_WORKOS_API_KEY are required in workos auth mode')
  } else {
    throw new Error(`unknown APP_AUTH_MODE ${String(e.authMode)}`)
  }
  return e
}

export function secureCookies(e: Env): boolean {
  return e.publicURL.startsWith('https://')
}
