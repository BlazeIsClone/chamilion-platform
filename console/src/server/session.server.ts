import { createHash } from 'node:crypto'
import { EncryptJWT, jwtDecrypt } from 'jose'
import { deleteCookie, getCookie, setCookie } from '@tanstack/react-start/server'
import { env, secureCookies, type Env } from './env.server'

export type Session = {
  accessToken: string
  refreshToken?: string
}

const maxAge = 60 * 60 * 24 * 14

// __Host- binds the cookie to this exact origin; browsers only accept it over HTTPS, so
// plain-HTTP local development uses an unprefixed name.
function cookieName(e: Env) {
  return secureCookies(e) ? '__Host-session' : 'session'
}

function cookieOptions(e: Env) {
  return { httpOnly: true, secure: secureCookies(e), sameSite: 'lax', path: '/' } as const
}

function key(e: Env) {
  return createHash('sha256').update(e.sessionSecret).digest()
}

export async function readSession(): Promise<Session | null> {
  const e = env()
  const raw = getCookie(cookieName(e))
  if (!raw) return null
  try {
    const { payload } = await jwtDecrypt(raw, key(e))
    if (typeof payload.at !== 'string') return null
    return { accessToken: payload.at, refreshToken: typeof payload.rt === 'string' ? payload.rt : undefined }
  } catch {
    return null
  }
}

export async function writeSession(s: Session) {
  const e = env()
  const jwe = await new EncryptJWT({ at: s.accessToken, rt: s.refreshToken })
    .setProtectedHeader({ alg: 'dir', enc: 'A256GCM' })
    .setIssuedAt()
    .setExpirationTime(`${maxAge}s`)
    .encrypt(key(e))
  setCookie(cookieName(e), jwe, { ...cookieOptions(e), maxAge })
}

export function clearSession() {
  const e = env()
  deleteCookie(cookieName(e), cookieOptions(e))
}
