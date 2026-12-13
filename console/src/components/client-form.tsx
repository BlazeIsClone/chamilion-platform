import { useForm } from '@tanstack/react-form'
import { z } from 'zod'
import { ApiError, type Client } from '@/api/client'
import { Button } from '@/components/ui/button'
import { ErrorNote } from '@/components/common'
import { FieldRow, TextArea, TextInput, errorText } from '@/components/fields'

const schema = z.object({
  name: z.string().trim().min(1, 'Enter a name').max(200),
  email: z.union([z.literal(''), z.email('Enter a valid email')]),
  phone: z.string().max(50),
  address: z.string().max(1000),
  notes: z.string().max(2000),
})

export type ClientValues = z.infer<typeof schema>

export function ClientForm({ client, pending, error, onSubmit }: { client?: Client; pending: boolean; error: unknown; onSubmit: (v: ClientValues) => Promise<unknown> }) {
  const form = useForm({
    defaultValues: { name: client?.name ?? '', email: client?.email ?? '', phone: client?.phone ?? '', address: client?.address ?? '', notes: client?.notes ?? '' },
    validators: { onSubmit: schema },
    onSubmit: ({ value }) => onSubmit(value),
  })
  const server = error instanceof ApiError ? error.fields : {}
  const field = (name: keyof ClientValues, label: string, input: (p: { id: string; value: string; onChange: (v: string) => void }) => React.ReactNode, hint?: string) => (
    <form.Field name={name}>
      {(f) => (
        <FieldRow id={f.name} label={label} hint={hint} error={errorText(f.state.meta) ?? server[name]}>
          {input({ id: f.name, value: f.state.value, onChange: f.handleChange })}
        </FieldRow>
      )}
    </form.Field>
  )
  return (
    <form
      className="grid gap-4 p-4"
      onSubmit={(e) => {
        e.preventDefault()
        void form.handleSubmit()
      }}
    >
      {field('name', 'Name', (p) => <TextInput id={p.id} value={p.value} onChange={(e) => p.onChange(e.target.value)} autoFocus={!client} />)}
      {field('phone', 'Phone', (p) => <TextInput id={p.id} type="tel" inputMode="tel" value={p.value} onChange={(e) => p.onChange(e.target.value)} />)}
      {field('email', 'Email', (p) => <TextInput id={p.id} type="email" inputMode="email" autoCapitalize="none" value={p.value} onChange={(e) => p.onChange(e.target.value)} />)}
      {field('address', 'Address', (p) => <TextArea id={p.id} value={p.value} onChange={(e) => p.onChange(e.target.value)} />, 'Printed on invoices')}
      {field('notes', 'Notes', (p) => <TextArea id={p.id} value={p.value} onChange={(e) => p.onChange(e.target.value)} />, 'Only your team sees this')}
      <ErrorNote error={error} />
      <Button type="submit" size="lg" className="h-12 text-base" disabled={pending}>
        Save
      </Button>
    </form>
  )
}
