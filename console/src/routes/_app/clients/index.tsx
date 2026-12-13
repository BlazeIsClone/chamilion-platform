import { useState } from 'react'
import { Link, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { Plus, Search } from 'lucide-react'
import { api, call, ws } from '@/api/client'
import { cn } from 'cn'
import { buttonVariants } from '@/components/ui/button'
import { Empty, ErrorNote, Loading, PageHeader, StickyAction } from '@/components/common'
import { TextInput } from '@/components/fields'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/clients/')({ component: Clients })

function Clients() {
  const w = useWorkspace()
  const [q, setQ] = useState('')
  const list = useQuery({
    queryKey: keys.clients(w.id, q),
    queryFn: () => call(api.GET('/v1/clients', { params: { header: ws(w.id), query: { q } } })),
    placeholderData: (prev) => prev,
  })
  return (
    <>
      <PageHeader title="Clients" />
      <div className="relative p-4">
        <Search className="text-muted-foreground absolute top-7 left-7 size-5" aria-hidden />
        <TextInput type="search" className="h-11 pl-10 text-base" placeholder="Search by name, phone or email" value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      <ErrorNote error={list.error} />
      {list.isPending ? (
        <Loading />
      ) : list.data?.items.length === 0 ? (
        <Empty title={q ? 'No matches' : 'No clients yet'} />
      ) : (
        <ul className="divide-y border-y">
          {list.data?.items.map((c) => (
            <li key={c.id}>
              <Link to="/clients/$clientId" params={{ clientId: c.id }} className="active:bg-accent block px-4 py-3">
                <p className="font-medium">{c.name}</p>
                <p className="text-muted-foreground text-sm">{c.phone || c.email || ' '}</p>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {can(w, 'billing.write') ? (
        <StickyAction>
          <Link to="/clients/new" className={cn(buttonVariants({ size: 'lg' }), 'h-12 flex-1 text-base')}>
            <Plus /> New client
          </Link>
        </StickyAction>
      ) : null}
    </>
  )
}
