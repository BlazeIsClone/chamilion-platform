import { createFileRoute } from '@tanstack/react-router'
import { timingSafeEqual } from 'node:crypto'
import { deleteCookie, getCookie } from '@tanstack/react-start/server'
import { env } from '@/server/env.server'
import { workosExchangeCode } from '@/server/auth.server'
import { writeSession } from '@/server/session.server'

function equal(a: string, b: string) {
  const x = Buffer.from(a)
  const y = Buffer.from(b)
  return x.length === y.length && timingSafeEqual(x, y)
}

export const Route = createFileRoute('/auth/callback')({
  server: {
    handlers: {
      GET: async ({ request }) => {
        const e = env()
        const params = new URL(request.url).searchParams
        const code = params.get('code')
        const state = params.get('state') ?? ''
        const expected = getCookie('oauth_state') ?? ''
        deleteCookie('oauth_state', { path: '/auth' })
        if (!code || !expected || !equal(state, expected)) {
          return new Response(null, { status: 302, headers: { location: `${e.publicURL}/login?error=state` } })
        }
        await writeSession(await workosExchangeCode(e, code))
        return new Response(null, { status: 302, headers: { location: `${e.publicURL}/` } })
      },
    },
  },
})
