import { Link, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { z } from 'zod'
import { api, call, ws } from '@/api/client'
import { cn } from 'cn'
import { buttonVariants } from '@/components/ui/button'
import { Empty, ErrorNote, Loading, PageHeader, StickyAction } from '@/components/common'
import { InvoiceRow } from '@/components/invoice-row'
import { useClientNames } from '@/lib/clients'
import { can, keys, useWorkspace } from '@/lib/workspace'

const search = z.object({
  status: z.enum(['draft', 'sent', 'partially_paid', 'paid', 'void']).optional(),
  overdue: z.boolean().optional(),
})

export const Route = createFileRoute('/_app/invoices/')({ validateSearch: search, component: Invoices })

const chips: { label: string; search: z.infer<typeof search> }[] = [
  { label: 'All', search: {} },
  { label: 'Overdue', search: { overdue: true } },
  { label: 'Unpaid', search: { status: 'sent' } },
  { label: 'Part paid', search: { status: 'partially_paid' } },
  { label: 'Drafts', search: { status: 'draft' } },
  { label: 'Paid', search: { status: 'paid' } },
  { label: 'Void', search: { status: 'void' } },
]

function Invoices() {
  const w = useWorkspace()
  const filter = Route.useSearch()
  const list = useQuery({
    queryKey: keys.invoices(w.id, filter),
    queryFn: () => call(api.GET('/v1/invoices', { params: { header: ws(w.id), query: filter } })),
  })
  const names = useClientNames(w.id)
  return (
    <>
      <PageHeader title="Invoices" />
      <div className="flex gap-2 overflow-x-auto px-4 py-3 [scrollbar-width:none]">
        {chips.map((c) => {
          const active = c.search.status === filter.status && !!c.search.overdue === !!filter.overdue
          return (
            <Link
              key={c.label}
              to="/invoices"
              search={c.search}
              className={`shrink-0 rounded-full border px-4 py-2 text-sm ${active ? 'bg-primary text-primary-foreground border-primary' : ''}`}
            >
              {c.label}
            </Link>
          )
        })}
      </div>
      <ErrorNote error={list.error} />
      {list.isPending ? (
        <Loading />
      ) : list.data?.items.length === 0 ? (
        <Empty title="Nothing here" />
      ) : (
        <ul className="divide-y border-y">
          {list.data?.items.map((inv) => <InvoiceRow key={inv.id} inv={inv} clientName={inv.client_id ? names.get(inv.client_id) : undefined} />)}
        </ul>
      )}
      {can(w, 'billing.write') ? (
        <StickyAction>
          <Link to="/invoices/new" className={cn(buttonVariants({ size: 'lg' }), 'h-12 flex-1 text-base')}>
            <Plus /> New invoice
          </Link>
        </StickyAction>
      ) : null}
    </>
  )
}
