import { createFileRoute } from '@tanstack/react-router'
import { proxy } from '@/server/proxy.server'

const handle = ({ request, params }: { request: Request; params: { _splat?: string } }) =>
  proxy(request, params._splat ?? '')

export const Route = createFileRoute('/api/$')({
  server: { handlers: { GET: handle, POST: handle, PUT: handle, PATCH: handle, DELETE: handle } },
})
