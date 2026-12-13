import { useEffect } from 'react'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, call, storeWorkspace } from '@/api/client'
import { ErrorNote, Loading } from '@/components/common'
import { keys } from '@/lib/workspace'

export const Route = createFileRoute('/invite/$token')({ component: AcceptInvite })

function AcceptInvite() {
  const { token } = Route.useParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const accept = useMutation({
    mutationFn: () => call(api.POST('/v1/invites/accept', { body: { token } })),
    onSuccess: async (r) => {
      storeWorkspace(r.workspace_id)
      qc.removeQueries({ queryKey: keys.me })
      await navigate({ to: '/' })
    },
  })
  const { mutate } = accept
  useEffect(() => mutate(), [mutate])
  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-4 p-6">
      {accept.isError ? (
        <>
          <h1 className="text-xl font-semibold">This invite cannot be used</h1>
          <ErrorNote error={accept.error} />
          <p className="text-muted-foreground text-sm">It may have expired, been revoked, or been sent to a different email address.</p>
        </>
      ) : (
        <Loading />
      )}
    </main>
  )
}
