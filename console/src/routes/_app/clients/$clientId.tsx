import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Archive, ArchiveRestore } from 'lucide-react'
import { api, call, ws } from '@/api/client'
import { Button } from '@/components/ui/button'
import { ErrorNote, Loading, PageHeader } from '@/components/common'
import { ClientForm, type ClientValues } from '@/components/client-form'
import { InvoiceRow } from '@/components/invoice-row'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/clients/$clientId')({ component: ClientPage })

function ClientPage() {
  const w = useWorkspace()
  const { clientId } = Route.useParams()
  const qc = useQueryClient()
  const client = useQuery({
    queryKey: keys.client(w.id, clientId),
    queryFn: () => call(api.GET('/v1/clients/{clientId}', { params: { header: ws(w.id), path: { clientId } } })),
  })
  const invoices = useQuery({
    queryKey: keys.invoices(w.id, { client_id: clientId }),
    queryFn: () => call(api.GET('/v1/invoices', { params: { header: ws(w.id), query: { client_id: clientId } } })),
  })
  const update = useMutation({
    mutationFn: (body: Partial<ClientValues> & { archived?: boolean }) =>
      call(api.PATCH('/v1/clients/{clientId}', { params: { header: ws(w.id), path: { clientId } }, body })),
    onSuccess: (c) => {
      qc.setQueryData(keys.client(w.id, clientId), c)
      void qc.invalidateQueries({ queryKey: ['ws', w.id, 'clients'] })
    },
  })
  if (client.isPending) return <Loading />
  if (client.isError) return <ErrorNote error={client.error} />
  const c = client.data
  const write = can(w, 'billing.write')
  return (
    <>
      <PageHeader
        title={c.name}
        back="/clients"
        action={
          write ? (
            <Button variant="ghost" size="sm" onClick={() => update.mutate({ archived: !c.archived })}>
              {c.archived ? <ArchiveRestore /> : <Archive />}
              {c.archived ? 'Restore' : 'Archive'}
            </Button>
          ) : undefined
        }
      />
      {c.archived ? <p className="bg-muted text-muted-foreground px-4 py-2 text-sm">Archived: hidden from lists and new invoices.</p> : null}
      {write ? (
        <ClientForm key={c.updated_at} client={c} pending={update.isPending} error={update.error} onSubmit={(v) => update.mutateAsync(v)} />
      ) : (
        <div className="text-muted-foreground grid gap-1 p-4">
          {[c.phone, c.email, c.address].filter(Boolean).map((x) => (
            <p key={x}>{x}</p>
          ))}
        </div>
      )}
      <section className="pb-4">
        <h2 className="px-4 pb-2 font-semibold">Invoices</h2>
        <ul className="divide-y border-y">
          {invoices.data?.items.map((inv) => <InvoiceRow key={inv.id} inv={inv} clientName={c.name} />)}
        </ul>
      </section>
    </>
  )
}
