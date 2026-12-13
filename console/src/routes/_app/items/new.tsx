import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, call, ws } from '@/api/client'
import { PageHeader } from '@/components/common'
import { ItemForm, type ItemBody } from '@/components/item-form'
import { useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/items/new')({ component: NewItem })

function NewItem() {
  const w = useWorkspace()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: (body: ItemBody) => call(api.POST('/v1/items', { params: { header: ws(w.id) }, body })),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['ws', w.id, 'items'] })
      await navigate({ to: '/items', replace: true })
    },
  })
  return (
    <>
      <PageHeader title="New item" back="/items" />
      <ItemForm currency={w.currency} pending={create.isPending} error={create.error} onSubmit={(b) => create.mutateAsync(b)} />
    </>
  )
}
