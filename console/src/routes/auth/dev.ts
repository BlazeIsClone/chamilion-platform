import { createFileRoute } from '@tanstack/react-router'
import { env } from '@/server/env.server'
import { sameOrigin } from '@/server/csrf.server'
import { mintDevToken } from '@/server/auth.server'
import { writeSession } from '@/server/session.server'

// Dev login: anyone can be anyone, so env() refuses this mode in staging and production.
export const Route = createFileRoute('/auth/dev')({
  server: {
    handlers: {
      POST: async ({ request }) => {
        const e = env()
        if (e.authMode !== 'dev' || !sameOrigin(request, e.publicURL)) return new Response('forbidden', { status: 403 })
        const form = await request.formData()
        const handle = String(form.get('handle') ?? '').trim().toLowerCase()
        if (!/^[a-z0-9-]{1,32}$/.test(handle)) {
          return new Response(null, { status: 303, headers: { location: `${e.publicURL}/login?error=handle` } })
        }
        await writeSession({ accessToken: await mintDevToken(e, handle) })
        const next = String(form.get('next') ?? '/')
        const safe = next.startsWith('/') && !next.startsWith('//') ? next : '/'
        return new Response(null, { status: 303, headers: { location: `${e.publicURL}${safe}` } })
      },
    },
  },
})
