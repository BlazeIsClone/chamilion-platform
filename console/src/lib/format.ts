import type { InvoiceStatus } from '@/api/client'

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return ''
  const [y, m, d] = iso.slice(0, 10).split('-').map(Number)
  return new Date(y!, (m ?? 1) - 1, d).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

// Calendar dates are local days, not instants, so build them from local parts.
export function todayISO(): string {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

export const statusLabel: Record<InvoiceStatus, string> = {
  draft: 'Draft',
  sent: 'Unpaid',
  partially_paid: 'Part paid',
  paid: 'Paid',
  void: 'Void',
}
