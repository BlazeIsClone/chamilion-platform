import { useState } from 'react'
import { Link, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { Plus, Search } from 'lucide-react'
import { api, call, ws } from '@/api/client'
import { cn } from 'cn'
import { buttonVariants } from '@/components/ui/button'
import { Empty, ErrorNote, Loading, PageHeader, StickyAction } from '@/components/common'
import { TextInput } from '@/components/fields'
import { formatMoney } from '@/lib/money'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/items/')({ component: Items })

function Items() {
  const w = useWorkspace()
  const [q, setQ] = useState('')
  const list = useQuery({
    queryKey: keys.items(w.id, q),
    queryFn: () => call(api.GET('/v1/items', { params: { header: ws(w.id), query: { q } } })),
    placeholderData: (prev) => prev,
  })
  return (
    <>
      <PageHeader title="Catalog" />
      <div className="relative p-4">
        <Search className="text-muted-foreground absolute top-7 left-7 size-5" aria-hidden />
        <TextInput type="search" className="h-11 pl-10 text-base" placeholder="Search by name or SKU" value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      <ErrorNote error={list.error} />
      {list.isPending ? (
        <Loading />
      ) : list.data?.items.length === 0 ? (
        <Empty title={q ? 'No matches' : 'No products or services yet'}>Add the things you sell so invoices fill in prices and warranties for you.</Empty>
      ) : (
        <ul className="divide-y border-y">
          {list.data?.items.map((it) => (
            <li key={it.id}>
              <Link to="/items/$itemId" params={{ itemId: it.id }} className="active:bg-accent flex justify-between gap-3 px-4 py-3">
                <span>
                  <span className="block font-medium">{it.name}</span>
                  <span className="text-muted-foreground block text-sm">
                    {it.kind === 'service' ? 'Service' : 'Product'}
                    {it.sku ? ` · ${it.sku}` : ''}
                    {it.default_warranty_months ? ` · ${it.default_warranty_months} mo warranty` : ''}
                  </span>
                </span>
                <span className="shrink-0 text-right tabular-nums">
                  {formatMoney(it.unit_price, w.currency)}
                  {it.unit ? <span className="text-muted-foreground text-sm"> / {it.unit}</span> : null}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {can(w, 'billing.write') ? (
        <StickyAction>
          <Link to="/items/new" className={cn(buttonVariants({ size: 'lg' }), 'h-12 flex-1 text-base')}>
            <Plus /> New item
          </Link>
        </StickyAction>
      ) : null}
    </>
  )
}
