import { Navigate, Outlet, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { api, call, storeWorkspace, storedWorkspace, ws } from '@/api/client'
import { BottomNav } from '@/components/bottom-nav'
import { ErrorNote, Loading } from '@/components/common'
import { WorkspaceContext, keys } from '@/lib/workspace'

export const Route = createFileRoute('/_app')({ component: AppLayout })

function AppLayout() {
  const me = useQuery({ queryKey: keys.me, queryFn: () => call(api.GET('/v1/me')) })
  const list = me.data?.workspaces.filter((w) => !w.suspended) ?? []
  const stored = storedWorkspace()
  const activeId = list.find((w) => w.id === stored)?.id ?? list[0]?.id
  const workspace = useQuery({
    queryKey: keys.workspace(activeId ?? ''),
    queryFn: () => call(api.GET('/v1/workspace', { params: { header: ws(activeId!) } })),
    enabled: !!activeId,
  })

  if (me.isPending) return <Loading />
  if (me.isError) return <ErrorNote error={me.error} />
  if (!activeId) return me.isFetching ? <Loading /> : <Navigate to="/welcome" />
  if (activeId !== stored) storeWorkspace(activeId)
  if (workspace.isPending) return <Loading />
  if (workspace.isError) return <ErrorNote error={workspace.error} />

  return (
    <WorkspaceContext.Provider value={workspace.data}>
      <div className="mx-auto min-h-dvh max-w-2xl pb-[calc(9rem+env(safe-area-inset-bottom))]">
        <Outlet />
      </div>
      <BottomNav />
    </WorkspaceContext.Provider>
  )
}
