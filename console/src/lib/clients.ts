import { useQuery } from '@tanstack/react-query'
import { api, call, ws } from '@/api/client'
import { keys } from './workspace'

// Invoice summaries carry only the client id; one list of clients names them all.
export function useClientNames(workspaceId: string) {
  const q = useQuery({
    queryKey: keys.clients(workspaceId, '*all'),
    queryFn: () => call(api.GET('/v1/clients', { params: { header: ws(workspaceId), query: { archived: true } } })),
    staleTime: 60_000,
  })
  return new Map((q.data?.items ?? []).map((c) => [c.id, c.name]))
}
