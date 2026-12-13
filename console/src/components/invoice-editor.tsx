import { useEffect, useRef, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useForm, useStore } from '@tanstack/react-form'
import { Check, Minus, Package, Plus, Search, Trash2, UserPlus } from 'lucide-react'
import { ApiError, api, call, ws, type Client, type Invoice, type Item } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { ErrorNote, Loading, PageHeader, StickyAction } from '@/components/common'
import { FieldRow, MoneyInput, TextArea, TextInput, errorText } from '@/components/fields'
import { formatMoney, parseMoney, toMajorString } from '@/lib/money'
import { formatQuantity, lineAmount, parseQuantity, stepQuantity, withUnit } from '@/lib/quantity'
import { keys, useWorkspace } from '@/lib/workspace'

type LineValues = {
  item_id: string | null
  name: string
  description: string
  quantity: string
  unit: string
  unit_price: string
  serial_number: string
  warranty_months: string
  // Only steers the form: whether this line asks for a serial number and warranty.
  tracks_serial: boolean
}

export type EditorValues = {
  client_id: string | null
  issue_date: string
  due_date: string
  notes: string
  reference: string
  lines: LineValues[]
}

const blankLine: LineValues = {
  item_id: null, name: '', description: '', quantity: '1', unit: '', unit_price: '', serial_number: '', warranty_months: '', tracks_serial: false,
}
const blankValues: EditorValues = { client_id: null, issue_date: '', due_date: '', notes: '', reference: '', lines: [] }

// Drafts autosaved before a field existed lack it: fill the gaps from the blanks.
function upgrade(v: EditorValues): EditorValues {
  return { ...blankValues, ...v, lines: v.lines.map((l) => ({ ...blankLine, ...l })) }
}

export function valuesFrom(inv: Invoice): EditorValues {
  return {
    client_id: inv.client_id,
    issue_date: inv.issue_date ?? '',
    due_date: inv.due_date ?? '',
    notes: inv.notes,
    reference: inv.reference,
    lines: inv.lines.map((l) => ({
      item_id: l.item_id,
      name: l.name,
      description: l.description,
      quantity: String(l.quantity),
      unit: l.unit,
      unit_price: toMajorString(l.unit_price, inv.currency),
      serial_number: l.serial_number,
      warranty_months: l.warranty_months == null ? '' : String(l.warranty_months),
      tracks_serial: l.serial_number !== '' || l.warranty_months != null,
    })),
  }
}

const amountOf = (l: LineValues, currency: string) => lineAmount(parseQuantity(l.quantity) ?? 0, parseMoney(l.unit_price, currency) ?? 0)

function lineErrors(l: LineValues, currency: string): Partial<Record<keyof LineValues, string>> {
  const e: Partial<Record<keyof LineValues, string>> = {}
  if (!l.name.trim()) e.name = 'Enter what you are billing for'
  if (parseQuantity(l.quantity) === null) e.quantity = 'A number like 2 or 1.5'
  if (l.unit.trim().length > 20) e.unit = 'At most 20 characters'
  if (parseMoney(l.unit_price, currency) === null) e.unit_price = 'Enter a price, e.g. 1500.00'
  if (l.warranty_months.trim() && !/^\d{1,3}$/.test(l.warranty_months.trim())) e.warranty_months = 'Months, 0 to 120'
  return e
}

// Drafts survive a closed tab or a dropped connection: the form is saved on the device
// until the server has it.
const autosaveKey = (workspaceId: string, invoiceId?: string) => `invoice-draft:${workspaceId}:${invoiceId ?? 'new'}`

export function InvoiceEditor({ invoice }: { invoice?: Invoice }) {
  const w = useWorkspace()
  const currency = invoice?.currency ?? w.currency
  const navigate = useNavigate()
  const qc = useQueryClient()
  const storeKey = autosaveKey(w.id, invoice?.id)
  const [step, setStep] = useState<0 | 1 | 2>(invoice ? 1 : 0)
  const [submitted, setSubmitted] = useState(false)
  // Set once the server has the draft: form state still changes after that (submission
  // flags), and autosaving then would bring the old lines back into the next new invoice.
  const savedToServer = useRef(false)

  const saved = typeof localStorage !== 'undefined' ? localStorage.getItem(storeKey) : null
  const initial: EditorValues = saved ? upgrade(JSON.parse(saved) as EditorValues) : invoice ? valuesFrom(invoice) : blankValues

  const save = useMutation({
    mutationFn: async ({ v, issue }: { v: EditorValues; issue: boolean }) => {
      const body = {
        client_id: v.client_id,
        issue_date: v.issue_date || null,
        due_date: v.due_date || null,
        notes: v.notes,
        reference: v.reference,
        lines: v.lines.map((l) => ({
          item_id: l.item_id,
          name: l.name.trim(),
          description: l.description,
          // Exact: formatQuantity yields a short decimal that JSON carries unchanged.
          quantity: Number(formatQuantity(parseQuantity(l.quantity)!)),
          unit: l.unit.trim(),
          unit_price: parseMoney(l.unit_price, currency)!,
          serial_number: l.serial_number,
          warranty_months: l.warranty_months.trim() ? Number(l.warranty_months) : null,
        })),
      }
      const header = ws(w.id)
      const inv = invoice
        ? await call(api.PUT('/v1/invoices/{invoiceId}', { params: { header, path: { invoiceId: invoice.id } }, body }))
        : await call(api.POST('/v1/invoices', { params: { header }, body }))
      savedToServer.current = true
      localStorage.removeItem(storeKey)
      if (!issue) return { inv, issueError: undefined }
      // The draft is saved by now: an issue failure must not send the user back to a form
      // that would create a second draft, so it is reported on the invoice page instead.
      try {
        return { inv: await call(api.POST('/v1/invoices/{invoiceId}/issue', { params: { header, path: { invoiceId: inv.id } } })), issueError: undefined }
      } catch (err) {
        if (!(err instanceof ApiError)) throw err
        return { inv, issueError: err.message }
      }
    },
    onSuccess: async ({ inv, issueError }) => {
      await qc.invalidateQueries({ queryKey: keys.workspace(w.id) })
      qc.setQueryData(keys.invoice(w.id, inv.id), inv)
      await navigate({ to: '/invoices/$invoiceId', params: { invoiceId: inv.id }, search: { issue_error: issueError }, replace: true })
    },
  })

  const form = useForm({
    defaultValues: initial,
    onSubmitMeta: { issue: false },
    onSubmit: ({ value, meta }) => save.mutateAsync({ v: value, issue: meta.issue }),
  })

  useEffect(
    () =>
      form.store.subscribe(() => {
        if (!savedToServer.current) localStorage.setItem(storeKey, JSON.stringify(form.state.values))
      }).unsubscribe,
    [form, storeKey],
  )

  const values = useStore(form.store, (s) => s.values)
  const total = values.lines.reduce((sum, l) => sum + amountOf(l, currency), 0)
  const linesValid = values.lines.length > 0 && values.lines.every((l) => Object.keys(lineErrors(l, currency)).length === 0)

  const client = useQuery({
    queryKey: keys.client(w.id, values.client_id ?? ''),
    queryFn: () => call(api.GET('/v1/clients/{clientId}', { params: { header: ws(w.id), path: { clientId: values.client_id! } } })),
    enabled: !!values.client_id,
  })

  const discard = () => {
    localStorage.removeItem(storeKey)
    void navigate({ to: invoice ? '/invoices/$invoiceId' : '/invoices', params: { invoiceId: invoice?.id ?? '' } })
  }
  const submit = (issue: boolean) => {
    setSubmitted(true)
    if (!linesValid) {
      setStep(1)
      return
    }
    void form.handleSubmit({ issue })
  }

  const title = invoice ? 'Edit draft' : ['Who is this for?', 'What did you sell?', 'Review'][step]!
  const back = step > 0 && !(invoice && step === 1) ? () => setStep((s) => (s - 1) as 0 | 1) : discard

  return (
    <>
      <PageHeader title={title} onBack={back} action={saved ? <Button variant="ghost" size="sm" onClick={discard}>Discard</Button> : undefined} />
      {step === 0 ? (
        <ClientStep
          selected={values.client_id}
          onPick={(c) => {
            form.setFieldValue('client_id', c.id)
            setStep(1)
          }}
        />
      ) : null}

      {step === 1 ? (
        <div className="grid gap-3 p-4">
          {client.data ? (
            <button type="button" className="text-muted-foreground text-left text-sm" onClick={() => setStep(0)}>
              For <span className="text-foreground font-medium">{client.data.name}</span> · change
            </button>
          ) : (
            <button type="button" className="text-muted-foreground text-left text-sm underline" onClick={() => setStep(0)}>
              Choose a client
            </button>
          )}
          <form.Field name="lines" mode="array">
            {(lines) => (
              <>
                {lines.state.value.map((line, i) => (
                  <LineCard
                    key={i}
                    index={i}
                    line={line}
                    currency={currency}
                    trackSerials={w.track_serials_warranties}
                    showErrors={submitted}
                    onChange={(patch) => form.setFieldValue(`lines[${i}]`, { ...line, ...patch })}
                    onRemove={() => lines.removeValue(i)}
                  />
                ))}
                <ItemPicker
                  onPick={(it) =>
                    lines.pushValue({
                      ...blankLine,
                      item_id: it.id,
                      name: it.name,
                      description: it.description,
                      unit: it.unit,
                      unit_price: toMajorString(it.unit_price, currency),
                      ...(w.track_serials_warranties
                        ? {
                            tracks_serial: it.tracks_serial || it.default_warranty_months != null,
                            warranty_months: it.default_warranty_months == null ? '' : String(it.default_warranty_months),
                          }
                        : {}),
                    })
                  }
                  onCustom={() => lines.pushValue({ ...blankLine })}
                />
              </>
            )}
          </form.Field>
        </div>
      ) : null}

      {step === 2 ? (
        <div className="grid gap-4 p-4">
          <Card className="gap-2 p-4">
            <p className="text-muted-foreground text-sm">Bill to</p>
            <p className="font-medium">{client.data?.name ?? 'No client chosen'}</p>
          </Card>
          <Card className="gap-0 divide-y p-0">
            {values.lines.map((l, i) => (
              <div key={i} className="flex justify-between gap-3 px-4 py-3 text-sm">
                <span className="min-w-0">
                  <span className="block truncate">{l.name}</span>
                  <span className="text-muted-foreground block tabular-nums">
                    {withUnit(parseQuantity(l.quantity) ?? 0, l.unit.trim())} × {formatMoney(parseMoney(l.unit_price, currency) ?? 0, currency)}
                  </span>
                </span>
                <span className="tabular-nums">{formatMoney(amountOf(l, currency), currency)}</span>
              </div>
            ))}
            <div className="flex justify-between px-4 py-3 font-semibold">
              <span>Total</span>
              <span className="tabular-nums">{formatMoney(total, currency)}</span>
            </div>
          </Card>
          <form.Field name="reference">
            {(f) => (
              <FieldRow id={f.name} label="Reference (optional)" hint="PO, job, project or vehicle number. Printed on the invoice." error={errorText(f.state.meta)}>
                <TextInput id={f.name} value={f.state.value} maxLength={100} onChange={(e) => f.handleChange(e.target.value)} />
              </FieldRow>
            )}
          </form.Field>
          <div className="grid grid-cols-2 gap-3">
            <form.Field name="issue_date">
              {(f) => (
                <FieldRow id={f.name} label="Issue date" hint="Blank means today" error={errorText(f.state.meta)}>
                  <TextInput id={f.name} type="date" value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
                </FieldRow>
              )}
            </form.Field>
            <form.Field name="due_date">
              {(f) => (
                <FieldRow id={f.name} label="Due date" error={errorText(f.state.meta)}>
                  <TextInput id={f.name} type="date" value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
                </FieldRow>
              )}
            </form.Field>
          </div>
          <form.Field name="notes">
            {(f) => (
              <FieldRow id={f.name} label="Notes" hint="Printed on the invoice" error={errorText(f.state.meta)}>
                <TextArea id={f.name} value={f.state.value} maxLength={2000} onChange={(e) => f.handleChange(e.target.value)} />
              </FieldRow>
            )}
          </form.Field>
          <ServerErrors error={save.error} />
        </div>
      ) : null}

      {step > 0 ? (
        <StickyAction>
          {step === 1 ? (
            <>
              <div className="flex flex-1 flex-col justify-center">
                <span className="text-muted-foreground text-xs">Total</span>
                <span className="font-semibold tabular-nums">{formatMoney(total, currency)}</span>
              </div>
              <Button size="lg" className="h-12 flex-1 text-base" disabled={values.lines.length === 0} onClick={() => (linesValid ? setStep(2) : setSubmitted(true))}>
                Review
              </Button>
            </>
          ) : (
            <>
              <Button size="lg" variant="outline" className="h-12 flex-1 text-base" disabled={save.isPending} onClick={() => submit(false)}>
                Save draft
              </Button>
              <Button size="lg" className="h-12 flex-1 text-base" disabled={save.isPending || !values.client_id} onClick={() => submit(true)}>
                <Check /> Issue
              </Button>
            </>
          )}
        </StickyAction>
      ) : null}
    </>
  )
}

function ServerErrors({ error }: { error: unknown }) {
  if (!error) return null
  const fields = error instanceof ApiError ? Object.entries(error.fields) : []
  return (
    <div className="grid gap-1">
      <ErrorNote error={error} />
      {fields.map(([k, v]) => (
        <p key={k} className="text-destructive text-sm">
          {k.replace(/^lines\[(\d+)\]\./, (_, n) => `Line ${Number(n) + 1}: `).replace(/_/g, ' ')} {v}
        </p>
      ))}
    </div>
  )
}

function LineCard(props: {
  index: number
  line: LineValues
  currency: string
  trackSerials: boolean
  showErrors: boolean
  onChange: (patch: Partial<LineValues>) => void
  onRemove: () => void
}) {
  const { index, line, currency, trackSerials, showErrors, onChange, onRemove } = props
  const err = showErrors ? lineErrors(line, currency) : {}
  const id = (f: string) => `line-${index}-${f}`
  // Values already on the line stay visible even if tracking was turned off since, so
  // they can be cleared rather than silently blocking the save.
  const hasSerialValues = line.serial_number !== '' || line.warranty_months !== ''
  const showSerial = hasSerialValues || (trackSerials && line.tracks_serial)
  return (
    <Card className="gap-3 p-4">
      <div className="flex items-start gap-2">
        <div className="flex-1">
          <FieldRow id={id('name')} label="Item" error={err.name}>
            <TextInput id={id('name')} value={line.name} onChange={(e) => onChange({ name: e.target.value })} />
          </FieldRow>
        </div>
        <Button variant="ghost" size="icon" className="mt-6 size-11" onClick={onRemove} aria-label={`Remove line ${index + 1}`}>
          <Trash2 />
        </Button>
      </div>
      <div className="grid grid-cols-[auto_1fr] gap-3">
        <FieldRow id={id('quantity')} label="Qty" error={err.quantity}>
          <div className="flex items-center">
            <Button variant="outline" size="icon" className="size-11" aria-label="Less" onClick={() => onChange({ quantity: stepQuantity(line.quantity, -1) })}>
              <Minus />
            </Button>
            <TextInput id={id('quantity')} inputMode="decimal" autoComplete="off" className="h-11 w-16 text-center text-base tabular-nums" value={line.quantity} onChange={(e) => onChange({ quantity: e.target.value })} />
            <Button variant="outline" size="icon" className="size-11" aria-label="More" onClick={() => onChange({ quantity: stepQuantity(line.quantity, 1) })}>
              <Plus />
            </Button>
          </div>
        </FieldRow>
        <FieldRow id={id('unit')} label="Unit" error={err.unit}>
          <TextInput id={id('unit')} value={line.unit} maxLength={20} placeholder="pcs, hrs, kg" autoComplete="off" onChange={(e) => onChange({ unit: e.target.value })} />
        </FieldRow>
      </div>
      <div className="grid grid-cols-[1fr_auto] items-end gap-3">
        <FieldRow id={id('price')} label={`Price per ${line.unit.trim() || 'unit'} (${currency})`} error={err.unit_price}>
          <MoneyInput id={id('price')} value={line.unit_price} onChange={(e) => onChange({ unit_price: e.target.value })} placeholder="0.00" />
        </FieldRow>
        <p className="text-muted-foreground pb-3 text-right text-sm tabular-nums" aria-label="Line amount">
          {formatMoney(amountOf(line, currency), currency)}
        </p>
      </div>
      {showSerial ? (
        <div className="grid grid-cols-2 gap-3">
          <FieldRow id={id('serial')} label="Serial no.">
            <TextInput id={id('serial')} value={line.serial_number} autoCapitalize="characters" onChange={(e) => onChange({ serial_number: e.target.value })} />
          </FieldRow>
          <FieldRow id={id('warranty')} label="Warranty (months)" error={err.warranty_months}>
            <TextInput id={id('warranty')} inputMode="numeric" value={line.warranty_months} onChange={(e) => onChange({ warranty_months: e.target.value })} />
          </FieldRow>
        </div>
      ) : trackSerials ? (
        <button type="button" className="text-muted-foreground justify-self-start text-sm underline" onClick={() => onChange({ tracks_serial: true })}>
          Add serial no. or warranty
        </button>
      ) : null}
    </Card>
  )
}

function SearchBox({ value, onChange, placeholder }: { value: string; onChange: (v: string) => void; placeholder: string }) {
  return (
    <div className="relative">
      <Search className="text-muted-foreground absolute top-3 left-3 size-5" aria-hidden />
      <TextInput type="search" className="h-11 pl-10 text-base" value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} />
    </div>
  )
}

function ClientStep({ selected, onPick }: { selected: string | null; onPick: (c: Client) => void }) {
  const w = useWorkspace()
  const qc = useQueryClient()
  const [q, setQ] = useState('')
  const [adding, setAdding] = useState(false)
  const nameRef = useRef<HTMLInputElement>(null)
  const list = useQuery({
    queryKey: keys.clients(w.id, q),
    queryFn: () => call(api.GET('/v1/clients', { params: { header: ws(w.id), query: { q } } })),
    placeholderData: (prev) => prev,
  })
  const create = useMutation({
    mutationFn: (body: { name: string; phone: string }) => call(api.POST('/v1/clients', { params: { header: ws(w.id) }, body })),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: ['ws', w.id, 'clients'] })
      onPick(c)
    },
  })
  const [name, setName] = useState('')
  const [phone, setPhone] = useState('')
  return (
    <div className="grid gap-3 p-4">
      <SearchBox value={q} onChange={setQ} placeholder="Search clients" />
      <Button variant="outline" size="lg" className="h-12 justify-start text-base" onClick={() => setAdding(true)}>
        <UserPlus /> New client
      </Button>
      {list.isPending ? (
        <Loading />
      ) : (
        <ul className="bg-card divide-y rounded-lg border">
          {list.data?.items.map((c) => (
            <li key={c.id}>
              <button type="button" onClick={() => onPick(c)} className="active:bg-accent flex w-full items-center gap-3 px-4 py-3 text-left">
                <span className="flex-1">
                  <span className="block font-medium">{c.name}</span>
                  <span className="text-muted-foreground block text-sm">{c.phone || c.email}</span>
                </span>
                {c.id === selected ? <Check className="size-5" /> : null}
              </button>
            </li>
          ))}
        </ul>
      )}
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogContent initialFocus={nameRef}>
          <DialogHeader>
            <DialogTitle>New client</DialogTitle>
          </DialogHeader>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault()
              create.mutate({ name, phone })
            }}
          >
            <FieldRow id="new-client-name" label="Name" error={create.error instanceof ApiError ? create.error.fields.name : undefined}>
              <TextInput id="new-client-name" ref={nameRef} value={name} onChange={(e) => setName(e.target.value)} required />
            </FieldRow>
            <FieldRow id="new-client-phone" label="Phone">
              <TextInput id="new-client-phone" type="tel" inputMode="tel" value={phone} onChange={(e) => setPhone(e.target.value)} />
            </FieldRow>
            <ErrorNote error={create.error} />
            <Button type="submit" size="lg" className="h-12 text-base" disabled={create.isPending}>
              Add and continue
            </Button>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function ItemPicker({ onPick, onCustom }: { onPick: (it: Item) => void; onCustom: () => void }) {
  const w = useWorkspace()
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState('')
  const list = useQuery({
    queryKey: keys.items(w.id, q),
    queryFn: () => call(api.GET('/v1/items', { params: { header: ws(w.id), query: { q } } })),
    enabled: open,
    placeholderData: (prev) => prev,
  })
  return (
    <div className="grid grid-cols-2 gap-3">
      <Button variant="outline" size="lg" className="h-12 text-base" onClick={() => setOpen(true)}>
        <Package /> From catalog
      </Button>
      <Button variant="outline" size="lg" className="h-12 text-base" onClick={onCustom}>
        <Plus /> Custom line
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[85dvh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Add from catalog</DialogTitle>
          </DialogHeader>
          <SearchBox value={q} onChange={setQ} placeholder="Search products and services" />
          {list.isPending ? (
            <Loading />
          ) : list.data?.items.length === 0 ? (
            <p className="text-muted-foreground py-6 text-center text-sm">No items yet. Add what you sell in the Catalog tab.</p>
          ) : (
            <ul className="divide-y">
              {list.data?.items.map((it) => (
                <li key={it.id}>
                  <button
                    type="button"
                    className="active:bg-accent flex w-full justify-between gap-3 py-3 text-left"
                    onClick={() => {
                      onPick(it)
                      setOpen(false)
                    }}
                  >
                    <span>
                      <span className="block font-medium">{it.name}</span>
                      <span className="text-muted-foreground block text-sm">{it.sku}</span>
                    </span>
                    <span className="shrink-0 text-right tabular-nums">
                      {formatMoney(it.unit_price, w.currency)}
                      {it.unit ? <span className="text-muted-foreground text-sm"> / {it.unit}</span> : null}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
