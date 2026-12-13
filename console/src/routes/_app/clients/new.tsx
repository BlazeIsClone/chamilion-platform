import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, call, ws } from '@/api/client'
import { PageHeader } from '@/components/common'
import { ClientForm, type ClientValues } from '@/components/client-form'
import { useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/clients/new')({ component: NewClient })

function NewClient() {
  const w = useWorkspace()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: (body: ClientValues) => call(api.POST('/v1/clients', { params: { header: ws(w.id) }, body })),
    onSuccess: async (c) => {
      await qc.invalidateQueries({ queryKey: ['ws', w.id, 'clients'] })
      await navigate({ to: '/clients/$clientId', params: { clientId: c.id }, replace: true })
    },
  })
  return (
    <>
      <PageHeader title="New client" back="/clients" />
      <ClientForm pending={create.isPending} error={create.error} onSubmit={(v) => create.mutateAsync(v)} />
    </>
  )
}
