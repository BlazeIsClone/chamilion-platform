import { env, type Env } from './env.server'
import { sameOrigin } from './csrf.server'
import { clearSession, readSession, writeSession, type Session } from './session.server'
import { workosRefresh } from './auth.server'

// Only these reach the API: the browser's cookies and any Authorization it sends are
// dropped, and the token comes from the session alone.
const forwardHeaders = ['accept', 'content-type', 'x-workspace-id', 'x-request-id']

export function upstreamURL(e: Pick<Env, 'apiURL'>, request: Request, splat: string): URL | null {
  if (!/^(v1\/[A-Za-z0-9/_-]+|config)$/.test(splat)) return null
  const url = new URL(`${e.apiURL}/${splat}`)
  url.search = new URL(request.url).search
  return url
}

async function send(url: URL, request: Request, body: ArrayBuffer | undefined, token: string) {
  const headers = new Headers({ authorization: `Bearer ${token}` })
  for (const h of forwardHeaders) {
    const v = request.headers.get(h)
    if (v) headers.set(h, v)
  }
  return fetch(url, { method: request.method, headers, body, redirect: 'manual' })
}

function json(status: number, code: string, message: string) {
  return Response.json({ error: { code, message } }, { status })
}

export async function proxy(request: Request, splat: string): Promise<Response> {
  try {
    return await forward(request, splat)
  } catch (err) {
    console.error('api proxy:', err)
    return json(502, 'upstream_unavailable', 'The service is unavailable. Please try again shortly.')
  }
}

async function forward(request: Request, splat: string): Promise<Response> {
  const e = env()
  if (!sameOrigin(request, e.publicURL)) return json(403, 'csrf', 'cross-site request refused')
  const url = upstreamURL(e, request, splat)
  if (!url) return json(404, 'not_found', 'not found')
  const session = await readSession()
  if (!session) return json(401, 'unauthenticated', 'sign in again')

  const body = request.method === 'GET' || request.method === 'HEAD' ? undefined : await request.arrayBuffer()
  let res = await send(url, request, body, session.accessToken)
  if (res.status === 401 && session.refreshToken && e.authMode === 'workos') {
    let fresh: Session | null = null
    try {
      fresh = await workosRefresh(e, session.refreshToken)
    } catch {
      clearSession()
    }
    if (fresh) {
      await writeSession(fresh)
      res = await send(url, request, body, fresh.accessToken)
    }
  }

  const headers = new Headers()
  for (const h of ['content-type', 'x-request-id']) {
    const v = res.headers.get(h)
    if (v) headers.set(h, v)
  }
  headers.set('cache-control', 'no-store')
  return new Response(res.body, { status: res.status, headers })
}
