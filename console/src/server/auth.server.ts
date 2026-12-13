import { SignJWT } from 'jose'
import { WorkOS } from '@workos-inc/node'
import type { Env } from './env.server'
import type { Session } from './session.server'

// Same claims as the API's dev verifier (internal/platform/auth/dev.go).
export async function mintDevToken(e: Env, handle: string): Promise<string> {
  return new SignJWT({ email: `${handle}@example.test`, name: handle })
    .setProtectedHeader({ alg: 'HS256' })
    .setSubject(`dev|${handle}`)
    .setIssuer('dev-auth')
    .setAudience('app-api-dev')
    .setIssuedAt()
    .setExpirationTime('12h')
    .sign(new TextEncoder().encode(e.devAuthSecret))
}

function workos(e: Env) {
  return new WorkOS(e.workosAPIKey, { clientId: e.workosClientID })
}

export function workosAuthorizationURL(e: Env, state: string): string {
  return workos(e).userManagement.getAuthorizationUrl({
    provider: 'authkit',
    clientId: e.workosClientID,
    redirectUri: `${e.publicURL}/auth/callback`,
    state,
  })
}

export async function workosExchangeCode(e: Env, code: string): Promise<Session> {
  const r = await workos(e).userManagement.authenticateWithCode({ clientId: e.workosClientID, code })
  return { accessToken: r.accessToken, refreshToken: r.refreshToken }
}

export async function workosRefresh(e: Env, refreshToken: string): Promise<Session> {
  const r = await workos(e).userManagement.authenticateWithRefreshToken({ clientId: e.workosClientID, refreshToken })
  return { accessToken: r.accessToken, refreshToken: r.refreshToken }
}

export async function workosLogoutURL(e: Env, accessToken: string): Promise<string | null> {
  try {
    const [, payload] = accessToken.split('.')
    const sid = JSON.parse(Buffer.from(payload ?? '', 'base64url').toString()).sid
    return typeof sid === 'string' ? workos(e).userManagement.getLogoutUrl({ sessionId: sid, returnTo: `${e.publicURL}/login` }) : null
  } catch {
    return null
  }
}
