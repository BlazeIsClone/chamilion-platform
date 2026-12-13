import { useRef, useState } from 'react'
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Ban, Check, Pencil, Trash2, Wallet } from 'lucide-react'
import { z } from 'zod'
import { api, call, ws, type Invoice } from '@/api/client'
import { cn } from 'cn'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { ErrorNote, Loading, PageHeader, StatusBadge, StickyAction } from '@/components/common'
import { FieldRow, MoneyInput, NativeSelect, TextInput } from '@/components/fields'
import { formatDate, statusLabel, todayISO } from '@/lib/format'
import { formatMoney, parseMoney, toMajorString } from '@/lib/money'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/invoices/$invoiceId/')({
  validateSearch: z.object({ issue_error: z.string().optional() }),
  component: InvoicePage,
})

const methods = [
  ['cash', 'Cash'],
  ['bank_transfer', 'Bank transfer'],
  ['card', 'Card'],
  ['other', 'Other'],
] as const

function useInvoiceAction<T>(invoiceId: string, fn: (header: { 'X-Workspace-ID': string }, arg: T) => Promise<Invoice>) {
  const w = useWorkspace()
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (arg: T) => fn(ws(w.id), arg),
    onSuccess: (inv) => {
      qc.setQueryData(keys.invoice(w.id, invoiceId), inv)
      void qc.invalidateQueries({ queryKey: keys.workspace(w.id), predicate: (q) => q.queryKey[2] !== 'invoice' })
    },
  })
}

function InvoicePage() {
  const w = useWorkspace()
  const { invoiceId } = Route.useParams()
  const { issue_error } = Route.useSearch()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const path = { invoiceId }
  const q = useQuery({
    queryKey: keys.invoice(w.id, invoiceId),
    queryFn: () => call(api.GET('/v1/invoices/{invoiceId}', { params: { header: ws(w.id), path } })),
  })
  const client = useQuery({
    queryKey: keys.client(w.id, q.data?.client_id ?? ''),
    queryFn: () => call(api.GET('/v1/clients/{clientId}', { params: { header: ws(w.id), path: { clientId: q.data!.client_id! } } })),
    enabled: !!q.data?.client_id && !q.data.bill_to,
  })

  const issue = useInvoiceAction<void>(invoiceId, (header) => call(api.POST('/v1/invoices/{invoiceId}/issue', { params: { header, path } })))
  const voidIt = useInvoiceAction<string>(invoiceId, (header, reason) => call(api.POST('/v1/invoices/{invoiceId}/void', { params: { header, path }, body: { reason } })))
  const pay = useInvoiceAction<{ amount: number; method: (typeof methods)[number][0]; paid_on: string; reference: string }>(invoiceId, (header, body) =>
    call(api.POST('/v1/invoices/{invoiceId}/payments', { params: { header, path }, body })),
  )
  const unpay = useInvoiceAction<string>(invoiceId, (header, paymentId) =>
    call(api.DELETE('/v1/invoices/{invoiceId}/payments/{paymentId}', { params: { header, path: { invoiceId, paymentId } } })),
  )
  const remove = useMutation({
    mutationFn: () => call(api.DELETE('/v1/invoices/{invoiceId}', { params: { header: ws(w.id), path } })),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: keys.invoice(w.id, invoiceId) })
      await qc.invalidateQueries({ queryKey: keys.workspace(w.id) })
      await navigate({ to: '/invoices', replace: true })
    },
  })

  const [dialog, setDialog] = useState<'pay' | 'void' | 'delete' | null>(null)

  if (q.isPending) return <Loading />
  if (q.isError) return <ErrorNote error={q.error} />
  const inv = q.data
  const cur = inv.currency
  const write = can(w, 'billing.write')
  const canPay = can(w, 'payments.record') && (inv.status === 'sent' || inv.status === 'partially_paid')
  const billTo = inv.bill_to ?? (client.data ? { name: client.data.name, email: client.data.email, phone: client.data.phone, address: client.data.address } : null)
  const actionError = issue.error ?? voidIt.error ?? unpay.error ?? remove.error ?? (issue_error && !issue.isSuccess ? new Error(issue_error) : null)

  return (
    <>
      <PageHeader title={inv.number || 'Draft invoice'} back="/invoices" />
      <div className="grid gap-4 p-4">
        <div className="flex items-center justify-between">
          <StatusBadge status={inv.status} overdue={inv.overdue} />
          <span className="text-muted-foreground text-sm">
            {inv.issue_date ? `Issued ${formatDate(inv.issue_date)}` : null}
            {inv.due_date ? ` · Due ${formatDate(inv.due_date)}` : null}
          </span>
        </div>
        <ErrorNote error={actionError} />

        <Card className="gap-1 p-4">
          <p className="text-muted-foreground text-sm">Bill to</p>
          {billTo ? (
            <>
              {inv.client_id ? (
                <Link to="/clients/$clientId" params={{ clientId: inv.client_id }} className="font-medium">
                  {billTo.name}
                </Link>
              ) : null}
              {[billTo.phone, billTo.email, billTo.address].filter(Boolean).map((x) => (
                <p key={x} className="text-muted-foreground text-sm whitespace-pre-line">
                  {x}
                </p>
              ))}
            </>
          ) : (
            <p className="text-muted-foreground">No client yet</p>
          )}
          {inv.reference ? <p className="text-muted-foreground mt-2 text-sm">Reference: <span className="text-foreground">{inv.reference}</span></p> : null}
        </Card>

        <Card className="gap-0 divide-y p-0">
          {inv.lines.map((l) => (
            <div key={l.id} className="grid gap-1 px-4 py-3">
              <div className="flex justify-between gap-3">
                <span className="font-medium">{l.name}</span>
                <span className="tabular-nums">{formatMoney(l.amount, cur)}</span>
              </div>
              <p className="text-muted-foreground text-sm">
                {l.unit ? `${l.quantity} ${l.unit}` : l.quantity} × {formatMoney(l.unit_price, cur)}
                {l.serial_number ? ` · S/N ${l.serial_number}` : ''}
              </p>
              {l.warranty_months ? (
                <p className="text-muted-foreground text-sm">
                  Warranty {l.warranty_months} months{l.warranty_expires_on ? `, until ${formatDate(l.warranty_expires_on)}` : ''}
                </p>
              ) : null}
            </div>
          ))}
          <div className="grid gap-1 px-4 py-3 tabular-nums">
            <Row label="Total" value={formatMoney(inv.total, cur)} strong />
            {inv.paid > 0 ? <Row label="Paid" value={formatMoney(inv.paid, cur)} /> : null}
            {inv.status !== 'draft' && inv.status !== 'void' ? <Row label="Balance" value={formatMoney(inv.balance, cur)} strong /> : null}
          </div>
        </Card>

        {inv.notes ? (
          <Card className="gap-1 p-4">
            <p className="text-muted-foreground text-sm">Notes</p>
            <p className="whitespace-pre-line">{inv.notes}</p>
          </Card>
        ) : null}

        {inv.payments.length > 0 ? (
          <section className="grid gap-2">
            <h2 className="font-semibold">Payments</h2>
            <Card className="gap-0 divide-y p-0">
              {inv.payments.map((p) => (
                <div key={p.id} className="flex items-center gap-3 px-4 py-3">
                  <div className="flex-1">
                    <p className="font-medium tabular-nums">{formatMoney(p.amount, cur)}</p>
                    <p className="text-muted-foreground text-sm">
                      {formatDate(p.paid_on)} · {methods.find((m) => m[0] === p.method)?.[1]}
                      {p.reference ? ` · ${p.reference}` : ''}
                    </p>
                  </div>
                  {can(w, 'payments.record') ? (
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-11"
                      aria-label="Delete payment"
                      disabled={unpay.isPending}
                      onClick={() => {
                        if (confirm('Delete this payment? Only do this if it was recorded by mistake.')) unpay.mutate(p.id)
                      }}
                    >
                      <Trash2 />
                    </Button>
                  ) : null}
                </div>
              ))}
            </Card>
          </section>
        ) : null}

        <section className="grid gap-2">
          <h2 className="font-semibold">History</h2>
          <ol className="text-muted-foreground grid gap-1 text-sm">
            {inv.history.map((h, i) => (
              <li key={i}>
                {new Date(h.created_at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })} · {statusLabel[h.to]}
                {h.note ? ` (${h.note})` : ''}
              </li>
            ))}
          </ol>
        </section>

        {write && inv.status === 'sent' && inv.payments.length === 0 ? (
          <Button variant="ghost" className="text-destructive justify-self-start" onClick={() => setDialog('void')}>
            <Ban /> Void invoice
          </Button>
        ) : null}
        {write && inv.status === 'draft' ? (
          <Button variant="ghost" className="text-destructive justify-self-start" onClick={() => setDialog('delete')}>
            <Trash2 /> Delete draft
          </Button>
        ) : null}
      </div>

      {inv.status === 'draft' && write ? (
        <StickyAction>
          <Link to="/invoices/$invoiceId/edit" params={{ invoiceId }} className={cn(buttonVariants({ variant: 'outline', size: 'lg' }), 'h-12 flex-1 text-base')}>
            <Pencil /> Edit
          </Link>
          <Button size="lg" className="h-12 flex-1 text-base" disabled={issue.isPending} onClick={() => issue.mutate()}>
            <Check /> Issue
          </Button>
        </StickyAction>
      ) : canPay ? (
        <StickyAction>
          <Button size="lg" className="h-12 flex-1 text-base" onClick={() => setDialog('pay')}>
            <Wallet /> Record payment
          </Button>
        </StickyAction>
      ) : null}

      <PaymentDialog
        open={dialog === 'pay'}
        onOpenChange={(o) => setDialog(o ? 'pay' : null)}
        currency={cur}
        balance={inv.balance}
        pending={pay.isPending}
        error={pay.error}
        onSubmit={(body) => pay.mutate(body, { onSuccess: () => setDialog(null) })}
      />
      <Confirm
        open={dialog === 'void'}
        onOpenChange={(o) => setDialog(o ? 'void' : null)}
        title="Void this invoice?"
        description="It keeps its number but no longer counts as owed. This cannot be undone."
        reason
        action="Void"
        pending={voidIt.isPending}
        onConfirm={(reason) => voidIt.mutate(reason, { onSuccess: () => setDialog(null) })}
      />
      <Confirm
        open={dialog === 'delete'}
        onOpenChange={(o) => setDialog(o ? 'delete' : null)}
        title="Delete this draft?"
        description="Drafts have no number yet, so nothing is lost from your records."
        action="Delete"
        pending={remove.isPending}
        onConfirm={() => remove.mutate()}
      />
    </>
  )
}

function Row({ label, value, strong }: { label: string; value: string; strong?: boolean }) {
  return (
    <div className={`flex justify-between ${strong ? 'font-semibold' : 'text-muted-foreground'}`}>
      <span>{label}</span>
      <span>{value}</span>
    </div>
  )
}

function PaymentDialog(props: {
  open: boolean
  onOpenChange: (o: boolean) => void
  currency: string
  balance: number
  pending: boolean
  error: unknown
  onSubmit: (body: { amount: number; method: (typeof methods)[number][0]; paid_on: string; reference: string }) => void
}) {
  // initialFocus, not autoFocus: autoFocus runs before the dialog records the opener,
  // so focus would not return to it on close.
  const amountRef = useRef<HTMLInputElement>(null)
  const { open, onOpenChange, currency, balance, pending, error, onSubmit } = props
  const [amount, setAmount] = useState('')
  const [method, setMethod] = useState<(typeof methods)[number][0]>('cash')
  const [paidOn, setPaidOn] = useState(todayISO())
  const [reference, setReference] = useState('')
  const minor = parseMoney(amount, currency)
  const invalid = minor === null || minor <= 0 || minor > balance
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (o) setAmount(toMajorString(balance, currency))
        onOpenChange(o)
      }}
    >
      <DialogContent initialFocus={amountRef}>
        <DialogHeader>
          <DialogTitle>Record payment</DialogTitle>
          <DialogDescription>Balance {formatMoney(balance, currency)}</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            if (!invalid) onSubmit({ amount: minor, method, paid_on: paidOn, reference })
          }}
        >
          <FieldRow id="pay-amount" label={`Amount (${currency})`} error={amount && invalid ? `Between 0 and ${formatMoney(balance, currency)}` : undefined}>
            <MoneyInput id="pay-amount" ref={amountRef} value={amount} onChange={(e) => setAmount(e.target.value)} />
          </FieldRow>
          <FieldRow id="pay-method" label="Method">
            <NativeSelect id="pay-method" value={method} onChange={(e) => setMethod(e.target.value as typeof method)}>
              {methods.map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </NativeSelect>
          </FieldRow>
          <FieldRow id="pay-date" label="Paid on">
            <TextInput id="pay-date" type="date" value={paidOn} onChange={(e) => setPaidOn(e.target.value)} required />
          </FieldRow>
          <FieldRow id="pay-ref" label="Reference" hint="Receipt or transfer number">
            <TextInput id="pay-ref" value={reference} maxLength={200} onChange={(e) => setReference(e.target.value)} />
          </FieldRow>
          <ErrorNote error={error} />
          <Button type="submit" size="lg" className="h-12 text-base" disabled={pending || invalid}>
            Record
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function Confirm(props: {
  open: boolean
  onOpenChange: (o: boolean) => void
  title: string
  description: string
  action: string
  reason?: boolean
  pending: boolean
  onConfirm: (reason: string) => void
}) {
  const [reason, setReason] = useState('')
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{props.title}</DialogTitle>
          <DialogDescription>{props.description}</DialogDescription>
        </DialogHeader>
        {props.reason ? (
          <FieldRow id="confirm-reason" label="Reason">
            <TextInput id="confirm-reason" value={reason} maxLength={500} onChange={(e) => setReason(e.target.value)} />
          </FieldRow>
        ) : null}
        <div className="grid grid-cols-2 gap-3">
          <Button variant="outline" size="lg" className="h-12" onClick={() => props.onOpenChange(false)}>
            Cancel
          </Button>
          <Button variant="destructive" size="lg" className="h-12" disabled={props.pending} onClick={() => props.onConfirm(reason)}>
            {props.action}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  )
}
