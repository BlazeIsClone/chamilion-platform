import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Archive, ArchiveRestore } from 'lucide-react'
import { api, call, ws } from '@/api/client'
import { Button } from '@/components/ui/button'
import { ErrorNote, Loading, PageHeader } from '@/components/common'
import { ItemForm, type ItemBody } from '@/components/item-form'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/items/$itemId')({ component: ItemPage })

function ItemPage() {
  const w = useWorkspace()
  const { itemId } = Route.useParams()
  const qc = useQueryClient()
  const item = useQuery({
    queryKey: keys.item(w.id, itemId),
    queryFn: () => call(api.GET('/v1/items/{itemId}', { params: { header: ws(w.id), path: { itemId } } })),
  })
  const update = useMutation({
    mutationFn: (body: Partial<ItemBody> & { archived?: boolean }) =>
      call(api.PATCH('/v1/items/{itemId}', { params: { header: ws(w.id), path: { itemId } }, body })),
    onSuccess: (it) => {
      qc.setQueryData(keys.item(w.id, itemId), it)
      void qc.invalidateQueries({ queryKey: ['ws', w.id, 'items'] })
    },
  })
  if (item.isPending) return <Loading />
  if (item.isError) return <ErrorNote error={item.error} />
  const it = item.data
  const write = can(w, 'billing.write')
  return (
    <>
      <PageHeader
        title={it.name}
        back="/items"
        action={
          write ? (
            <Button variant="ghost" size="sm" onClick={() => update.mutate({ archived: !it.archived })}>
              {it.archived ? <ArchiveRestore /> : <Archive />}
              {it.archived ? 'Restore' : 'Archive'}
            </Button>
          ) : undefined
        }
      />
      {it.archived ? <p className="bg-muted text-muted-foreground px-4 py-2 text-sm">Archived: hidden from the catalog and new invoices.</p> : null}
      <ItemForm key={it.updated_at} item={it} currency={w.currency} pending={update.isPending} error={update.error} onSubmit={(b) => update.mutateAsync(b)} />
    </>
  )
}
