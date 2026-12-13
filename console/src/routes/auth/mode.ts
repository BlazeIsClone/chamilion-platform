import { createFileRoute } from '@tanstack/react-router'
import { env } from '@/server/env.server'

export const Route = createFileRoute('/auth/mode')({
  server: { handlers: { GET: () => Response.json({ mode: env().authMode }) } },
})
