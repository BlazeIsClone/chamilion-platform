import { Link, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { api, call, ws } from '@/api/client'
import { cn } from 'cn'
import { buttonVariants } from '@/components/ui/button'
import { Empty, ErrorNote, Loading, PageHeader, StickyAction } from '@/components/common'
import { InvoiceRow } from '@/components/invoice-row'
import { useClientNames } from '@/lib/clients'
import { formatMoney } from '@/lib/money'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/')({ component: Dashboard })

// Amounts wrap rather than truncate: a shop owner must always see the whole number.
function Stat({ label, value, tone, to, search, big }: { label: string; value: string; tone?: string; to: string; search?: object; big?: boolean }) {
  return (
    <Link to={to} search={search} className={`bg-card active:bg-accent min-w-0 rounded-lg border p-4 ${big ? 'col-span-2' : ''}`}>
      <p className="text-muted-foreground text-sm">{label}</p>
      <p className={`mt-1 font-semibold tabular-nums [overflow-wrap:anywhere] ${big ? 'text-2xl' : 'text-base'} ${tone ?? ''}`}>{value}</p>
    </Link>
  )
}

function Dashboard() {
  const w = useWorkspace()
  const summary = useQuery({ queryKey: keys.summary(w.id), queryFn: () => call(api.GET('/v1/summary', { params: { header: ws(w.id) } })) })
  const recent = useQuery({ queryKey: keys.invoices(w.id), queryFn: () => call(api.GET('/v1/invoices', { params: { header: ws(w.id) } })) })
  const names = useClientNames(w.id)
  const totals = summary.data?.totals.length ? summary.data.totals : [{ currency: w.currency, outstanding: 0, overdue: 0, paid_this_month: 0 }]

  return (
    <>
      <PageHeader title={w.name} />
      <div className="flex flex-col gap-6 p-4">
        <ErrorNote error={summary.error ?? recent.error} />
        {summary.isPending ? (
          <Loading />
        ) : (
          totals.map((t) => (
            <section key={t.currency} className="grid grid-cols-[repeat(2,minmax(0,1fr))] gap-3">
              <Stat label="Outstanding" value={formatMoney(t.outstanding, t.currency)} to="/invoices" big />
              <Stat
                label={`Overdue (${summary.data?.overdue_count ?? 0})`}
                value={formatMoney(t.overdue, t.currency)}
                tone={t.overdue > 0 ? 'text-destructive' : undefined}
                to="/invoices"
                search={{ overdue: true }}
              />
              <Stat label="Paid this month" value={formatMoney(t.paid_this_month, t.currency)} to="/invoices" search={{ status: 'paid' }} />
            </section>
          ))
        )}
        {summary.data?.drafts ? (
          <Link to="/invoices" search={{ status: 'draft' }} className="text-muted-foreground -mt-3 text-sm underline">
            {summary.data.drafts === 1 ? '1 draft' : `${summary.data.drafts} drafts`} not issued yet
          </Link>
        ) : null}
        <section>
          <div className="mb-2 flex items-center justify-between">
            <h2 className="font-semibold">Recent invoices</h2>
            <Link to="/invoices" className="text-muted-foreground text-sm">
              See all
            </Link>
          </div>
          {recent.data?.items.length === 0 ? (
            <Empty title="No invoices yet">Create your first invoice in under a minute.</Empty>
          ) : (
            <ul className="bg-card divide-y rounded-lg border">
              {recent.data?.items.slice(0, 5).map((inv) => <InvoiceRow key={inv.id} inv={inv} clientName={inv.client_id ? names.get(inv.client_id) : undefined} />)}
            </ul>
          )}
        </section>
      </div>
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
