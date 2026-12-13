import { createFileRoute } from '@tanstack/react-router'
import { env } from '@/server/env.server'
import { sameOrigin } from '@/server/csrf.server'
import { workosLogoutURL } from '@/server/auth.server'
import { clearSession, readSession } from '@/server/session.server'

export const Route = createFileRoute('/auth/logout')({
  server: {
    handlers: {
      POST: async ({ request }) => {
        const e = env()
        if (!sameOrigin(request, e.publicURL)) return new Response('forbidden', { status: 403 })
        const session = await readSession()
        clearSession()
        const to = e.authMode === 'workos' && session ? await workosLogoutURL(e, session.accessToken) : null
        return new Response(null, { status: 303, headers: { location: to ?? `${e.publicURL}/login` } })
      },
    },
  },
})
