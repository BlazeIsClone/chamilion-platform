import type { ComponentProps, ReactNode } from 'react'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'

type Meta = { errors: unknown[]; isTouched: boolean; errorMap?: Record<string, unknown> }

// TanStack Form reports Zod issues as objects and our own errors as strings.
export function errorText(meta: Meta): string | undefined {
  const all = [...meta.errors, meta.errorMap?.onServer].filter(Boolean)
  const first = all[0]
  if (!first) return undefined
  return typeof first === 'string' ? first : ((first as { message?: string }).message ?? 'Invalid')
}

export function FieldRow({ id, label, hint, error, children }: { id: string; label: string; hint?: string; error?: string; children: ReactNode }) {
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {error ? (
        <p className="text-destructive text-sm" role="alert">
          {error}
        </p>
      ) : hint ? (
        <p className="text-muted-foreground text-sm">{hint}</p>
      ) : null}
    </div>
  )
}

export function TextInput(props: ComponentProps<typeof Input>) {
  return <Input className="h-11 text-base" {...props} />
}

export function MoneyInput(props: ComponentProps<typeof Input>) {
  return <Input className="h-11 text-base tabular-nums" inputMode="decimal" autoComplete="off" {...props} />
}

export function TextArea(props: ComponentProps<typeof Textarea>) {
  return <Textarea className="text-base" rows={3} {...props} />
}

export function NativeSelect(props: ComponentProps<'select'>) {
  return (
    <select
      className="border-input bg-background focus-visible:ring-ring/50 h-11 w-full rounded-md border px-3 text-base outline-none focus-visible:ring-[3px]"
      {...props}
    />
  )
}

export function CheckboxRow({ id, label, hint, checked, onChange }: { id: string; label: string; hint?: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label htmlFor={id} className="bg-card flex min-h-12 cursor-pointer items-start gap-3 rounded-lg border p-3">
      <input id={id} type="checkbox" className="accent-primary mt-0.5 size-5 shrink-0" checked={checked} onChange={(e) => onChange(e.target.checked)} />
      <span className="grid gap-0.5">
        <span className="text-sm font-medium">{label}</span>
        {hint ? <span className="text-muted-foreground text-sm">{hint}</span> : null}
      </span>
    </label>
  )
}
