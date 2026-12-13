import type { ReactNode } from 'react'
import { Link } from '@tanstack/react-router'
import { ChevronLeft, Loader2 } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import type { InvoiceStatus } from '@/api/client'
import { ApiError } from '@/api/client'
import { statusLabel } from '@/lib/format'

export function PageHeader({ title, back, onBack, action }: { title: string; back?: string; onBack?: () => void; action?: ReactNode }) {
  const cls = '-ml-2 flex size-10 items-center justify-center rounded-full'
  return (
    <header className="bg-background/95 sticky top-0 z-10 flex h-14 items-center gap-2 border-b px-4 backdrop-blur">
      {onBack ? (
        <button type="button" onClick={onBack} className={cls} aria-label="Back">
          <ChevronLeft className="size-6" />
        </button>
      ) : back ? (
        <Link to={back} className={cls} aria-label="Back">
          <ChevronLeft className="size-6" />
        </Link>
      ) : null}
      <h1 className="flex-1 truncate text-lg font-semibold">{title}</h1>
      {action}
    </header>
  )
}

const statusClass: Record<InvoiceStatus, string> = {
  draft: 'bg-muted text-muted-foreground',
  sent: 'bg-warning/15 text-foreground',
  partially_paid: 'bg-warning/25 text-foreground',
  paid: 'bg-success/15 text-success',
  void: 'bg-muted text-muted-foreground line-through',
}

export function StatusBadge({ status, overdue }: { status: InvoiceStatus; overdue?: boolean }) {
  if (overdue) return <Badge className="bg-destructive/15 text-destructive border-transparent">Overdue</Badge>
  return <Badge className={`${statusClass[status]} border-transparent`}>{statusLabel[status]}</Badge>
}

export function Loading() {
  return (
    <div className="text-muted-foreground flex justify-center p-10">
      <Loader2 className="size-6 animate-spin" aria-label="Loading" />
    </div>
  )
}

export function ErrorNote({ error }: { error: unknown }) {
  if (!error) return null
  const msg =
    error instanceof ApiError
      ? error.message
      : error instanceof TypeError
        ? 'No connection. Check your network and try again.'
        : ((error as { message?: string }).message ?? 'Something went wrong.')
  return (
    <p className="bg-destructive/10 text-destructive rounded-md p-3 text-sm" role="alert">
      {msg}
    </p>
  )
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="text-muted-foreground flex flex-col items-center gap-3 px-6 py-16 text-center">
      <p className="text-foreground font-medium">{title}</p>
      {children}
    </div>
  )
}

// Sits above the bottom nav so the main action is always under the thumb.
export function StickyAction({ children }: { children: ReactNode }) {
  return (
    <div className="bg-background/95 fixed inset-x-0 bottom-[calc(4rem+env(safe-area-inset-bottom))] z-10 border-t p-3 backdrop-blur">
      <div className="mx-auto flex max-w-2xl gap-2">{children}</div>
    </div>
  )
}
