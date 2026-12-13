import { useForm } from '@tanstack/react-form'
import { z } from 'zod'
import { ApiError, type Item } from '@/api/client'
import { Button } from '@/components/ui/button'
import { ErrorNote } from '@/components/common'
import { FieldRow, MoneyInput, NativeSelect, TextArea, TextInput, errorText } from '@/components/fields'
import { parseMoney, toMajorString } from '@/lib/money'

export type ItemBody = {
  kind: 'product' | 'service'
  name: string
  sku: string
  description: string
  unit_price: number
  default_warranty_months: number | null
}

export function ItemForm(props: { item?: Item; currency: string; pending: boolean; error: unknown; onSubmit: (b: ItemBody) => Promise<unknown> }) {
  const { item, currency, pending, error, onSubmit } = props
  const schema = z.object({
    kind: z.enum(['product', 'service']),
    name: z.string().trim().min(1, 'Enter a name').max(200),
    sku: z.string().max(100),
    description: z.string().max(2000),
    unit_price: z.string().refine((v) => parseMoney(v, currency) !== null, 'Enter a price, e.g. 1500.00'),
    warranty: z.string().regex(/^(\d{1,3})?$/, 'Months, 0 to 120').refine((v) => !v || Number(v) <= 120, 'At most 120 months'),
  })
  const form = useForm({
    defaultValues: {
      kind: item?.kind ?? 'product',
      name: item?.name ?? '',
      sku: item?.sku ?? '',
      description: item?.description ?? '',
      unit_price: item ? toMajorString(item.unit_price, currency) : '',
      warranty: item?.default_warranty_months == null ? '' : String(item.default_warranty_months),
    },
    validators: { onSubmit: schema },
    onSubmit: ({ value: v }) =>
      onSubmit({
        kind: v.kind,
        name: v.name.trim(),
        sku: v.sku,
        description: v.description,
        unit_price: parseMoney(v.unit_price, currency)!,
        default_warranty_months: v.warranty ? Number(v.warranty) : null,
      }),
  })
  const server = error instanceof ApiError ? error.fields : {}
  return (
    <form
      className="grid gap-4 p-4"
      onSubmit={(e) => {
        e.preventDefault()
        void form.handleSubmit()
      }}
    >
      <form.Field name="kind">
        {(f) => (
          <FieldRow id={f.name} label="Type">
            <NativeSelect id={f.name} value={f.state.value} onChange={(e) => f.handleChange(e.target.value as 'product' | 'service')}>
              <option value="product">Product</option>
              <option value="service">Service</option>
            </NativeSelect>
          </FieldRow>
        )}
      </form.Field>
      <form.Field name="name">
        {(f) => (
          <FieldRow id={f.name} label="Name" error={errorText(f.state.meta) ?? server.name}>
            <TextInput id={f.name} value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} autoFocus={!item} />
          </FieldRow>
        )}
      </form.Field>
      <form.Field name="unit_price">
        {(f) => (
          <FieldRow id={f.name} label={`Price (${currency})`} error={errorText(f.state.meta) ?? server.unit_price}>
            <MoneyInput id={f.name} value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} placeholder="0.00" />
          </FieldRow>
        )}
      </form.Field>
      <form.Field name="warranty">
        {(f) => (
          <FieldRow id={f.name} label="Default warranty (months)" hint="Leave blank for none" error={errorText(f.state.meta) ?? server.default_warranty_months}>
            <TextInput id={f.name} inputMode="numeric" value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
          </FieldRow>
        )}
      </form.Field>
      <form.Field name="sku">
        {(f) => (
          <FieldRow id={f.name} label="SKU / model" error={errorText(f.state.meta) ?? server.sku}>
            <TextInput id={f.name} value={f.state.value} autoCapitalize="characters" onChange={(e) => f.handleChange(e.target.value)} />
          </FieldRow>
        )}
      </form.Field>
      <form.Field name="description">
        {(f) => (
          <FieldRow id={f.name} label="Description" error={errorText(f.state.meta) ?? server.description}>
            <TextArea id={f.name} value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} />
          </FieldRow>
        )}
      </form.Field>
      <ErrorNote error={error} />
      <Button type="submit" size="lg" className="h-12 text-base" disabled={pending}>
        Save
      </Button>
    </form>
  )
}
