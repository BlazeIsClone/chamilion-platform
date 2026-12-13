import { Link } from '@tanstack/react-router'
import type { InvoiceSummary } from '@/api/client'
import { StatusBadge } from '@/components/common'
import { formatDate } from '@/lib/format'
import { formatMoney } from '@/lib/money'

// Unpaid invoices show what is still owed; the rest show their total.
const owing = (inv: InvoiceSummary) => inv.status === 'sent' || inv.status === 'partially_paid'

export function InvoiceRow({ inv, clientName }: { inv: InvoiceSummary; clientName?: string }) {
  return (
    <li>
      <Link
        to="/invoices/$invoiceId"
        params={{ invoiceId: inv.id }}
        className="active:bg-accent flex items-center gap-3 px-4 py-3"
      >
        <div className="min-w-0 flex-1">
          <p className="truncate font-medium">{clientName || 'No client'}</p>
          <p className="text-muted-foreground truncate text-sm">
            {inv.number || 'Draft'}
            {inv.due_date ? ` · due ${formatDate(inv.due_date)}` : ''}
          </p>
        </div>
        <div className="flex flex-col items-end gap-1">
          <span className="font-medium tabular-nums">{formatMoney(owing(inv) ? inv.balance : inv.total, inv.currency)}</span>
          <StatusBadge status={inv.status} overdue={inv.overdue} />
        </div>
      </Link>
    </li>
  )
}
