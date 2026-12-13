import { createFileRoute } from '@tanstack/react-router'
import { randomBytes } from 'node:crypto'
import { setCookie } from '@tanstack/react-start/server'
import { env, secureCookies } from '@/server/env.server'
import { workosAuthorizationURL } from '@/server/auth.server'

export const Route = createFileRoute('/auth/login')({
  server: {
    handlers: {
      GET: () => {
        const e = env()
        if (e.authMode !== 'workos') return Response.redirect(`${e.publicURL}/login`, 302)
        const state = randomBytes(32).toString('base64url')
        setCookie('oauth_state', state, { httpOnly: true, secure: secureCookies(e), sameSite: 'lax', path: '/auth', maxAge: 600 })
        return new Response(null, { status: 302, headers: { location: workosAuthorizationURL(e, state) } })
      },
    },
  },
})
