import { createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from '@tanstack/react-form'
import { z } from 'zod'
import { api, call, storeWorkspace } from '@/api/client'
import { Button } from '@/components/ui/button'
import { ErrorNote } from '@/components/common'
import { FieldRow, TextInput, errorText } from '@/components/fields'
import { keys } from '@/lib/workspace'

export const Route = createFileRoute('/welcome')({ component: Welcome })

const schema = z.object({
  name: z.string().trim().min(1, 'Enter your business name').max(200),
  currency: z.string().regex(/^[A-Za-z]{3}$/, 'Three letters, e.g. LKR'),
})

function slugify(name: string) {
  const base = name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40) || 'shop'
  return `${base}-${Math.random().toString(36).slice(2, 6)}`
}

function Welcome() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const create = useMutation({
    mutationFn: (v: z.infer<typeof schema>) =>
      call(api.POST('/v1/workspaces', { body: { name: v.name.trim(), slug: slugify(v.name), currency: v.currency.toUpperCase() } })),
    onSuccess: async (w) => {
      storeWorkspace(w.id)
      // Dropped rather than invalidated: the app layout must not render the cached
      // "no workspaces" answer, which would send the user straight back here.
      qc.removeQueries({ queryKey: keys.me })
      await navigate({ to: '/settings' })
    },
  })
  const form = useForm({
    defaultValues: { name: '', currency: 'LKR' },
    validators: { onSubmit: schema },
    onSubmit: ({ value }) => create.mutateAsync(value),
  })
  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-6 p-6">
      <div>
        <h1 className="text-2xl font-semibold">Set up your business</h1>
        <p className="text-muted-foreground mt-1">This name appears on your invoices. You can change it later.</p>
      </div>
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          void form.handleSubmit()
        }}
      >
        <form.Field name="name">
          {(f) => (
            <FieldRow id={f.name} label="Business name" error={errorText(f.state.meta)}>
              <TextInput id={f.name} value={f.state.value} onChange={(e) => f.handleChange(e.target.value)} onBlur={f.handleBlur} autoFocus />
            </FieldRow>
          )}
        </form.Field>
        <form.Field name="currency">
          {(f) => (
            <FieldRow id={f.name} label="Currency" error={errorText(f.state.meta)}>
              <TextInput id={f.name} value={f.state.value} maxLength={3} autoCapitalize="characters" onChange={(e) => f.handleChange(e.target.value)} />
            </FieldRow>
          )}
        </form.Field>
        <ErrorNote error={create.error} />
        <Button type="submit" size="lg" className="h-12 text-base" disabled={create.isPending}>
          Create
        </Button>
      </form>
      <p className="text-muted-foreground text-sm">Joining someone else's business? Open the invite link they sent you.</p>
    </main>
  )
}
