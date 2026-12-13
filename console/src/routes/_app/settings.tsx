import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { z } from 'zod'
import { ApiError, api, call, ws } from '@/api/client'
import { Button } from '@/components/ui/button'
import { ErrorNote, PageHeader } from '@/components/common'
import { CheckboxRow, FieldRow, TextArea, TextInput, errorText } from '@/components/fields'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/settings')({ component: SettingsPage })

const schema = z.object({
  name: z.string().trim().min(1, 'Enter a name').max(200),
  currency: z.string().regex(/^[A-Za-z]{3}$/, 'Three letters, e.g. LKR'),
  invoice_prefix: z.string().regex(/^[A-Z0-9-]{1,10}$/, 'Up to 10 capital letters, digits or dashes'),
  payment_details_text: z.string().max(2000),
  track_serials_warranties: z.boolean(),
})

function SettingsPage() {
  const w = useWorkspace()
  const qc = useQueryClient()
  const payments = can(w, 'workspace.payment_details.write')
  const save = useMutation({
    mutationFn: (v: z.infer<typeof schema>) => {
      const { payment_details_text, ...rest } = v
      const body = { ...rest, currency: v.currency.toUpperCase(), ...(payments ? { payment_details_text } : {}) }
      return call(api.PATCH('/v1/workspace', { params: { header: ws(w.id) }, body }))
    },
    onSuccess: (updated) => {
      qc.setQueryData(keys.workspace(w.id), { ...w, ...updated })
      void qc.invalidateQueries({ queryKey: keys.me })
    },
  })
  const form = useForm({
    defaultValues: {
      name: w.name,
      currency: w.currency,
      invoice_prefix: w.invoice_prefix,
      payment_details_text: w.payment_details_text,
      track_serials_warranties: w.track_serials_warranties,
    },
    validators: { onSubmit: schema },
    onSubmit: ({ value }) => save.mutateAsync(value),
  })
  const server = save.error instanceof ApiError ? save.error.fields : {}
  return (
    <>
      <PageHeader title="Business settings" back="/more" />
      <form
        className="grid gap-4 p-4"
        onSubmit={(e) => {
          e.preventDefault()
          void form.handleSubmit()
        }}
      >
        <form.Field name="name">
          {(f) => (
            <FieldRow id={f.name} label="Business name" hint="Shown on your invoices" error={errorText(f.state.meta) ?? server.name}>
              <TextInput id={f.name} value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
            </FieldRow>
          )}
        </form.Field>
        <div className="grid grid-cols-2 gap-3">
          <form.Field name="currency">
            {(f) => (
              <FieldRow id={f.name} label="Currency" hint="For new invoices" error={errorText(f.state.meta) ?? server.currency}>
                <TextInput id={f.name} value={f.state.value} maxLength={3} autoCapitalize="characters" onChange={(e) => f.handleChange(e.target.value)} />
              </FieldRow>
            )}
          </form.Field>
          <form.Field name="invoice_prefix">
            {(f) => (
              <FieldRow id={f.name} label="Invoice prefix" hint={`e.g. ${f.state.value || 'INV'}-00001`} error={errorText(f.state.meta) ?? server.invoice_prefix}>
                <TextInput id={f.name} value={f.state.value} maxLength={10} autoCapitalize="characters" onChange={(e) => f.handleChange(e.target.value.toUpperCase())} />
              </FieldRow>
            )}
          </form.Field>
        </div>
        <form.Field name="track_serials_warranties">
          {(f) => (
            <CheckboxRow
              id={f.name}
              label="Serial numbers & warranties"
              hint="Record a serial number and warranty on invoice lines, e.g. for electronics or appliances"
              checked={f.state.value}
              onChange={f.handleChange}
            />
          )}
        </form.Field>
        {payments ? (
          <form.Field name="payment_details_text">
            {(f) => (
              <FieldRow id={f.name} label="Payment details" hint="Bank account or other ways to pay, printed on invoices" error={errorText(f.state.meta) ?? server.payment_details_text}>
                <TextArea id={f.name} rows={4} value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
              </FieldRow>
            )}
          </form.Field>
        ) : null}
        <ErrorNote error={save.error} />
        {save.isSuccess ? <p className="text-success text-sm">Saved.</p> : null}
        <Button type="submit" size="lg" className="h-12 text-base" disabled={save.isPending}>
          Save
        </Button>
      </form>
    </>
  )
}
