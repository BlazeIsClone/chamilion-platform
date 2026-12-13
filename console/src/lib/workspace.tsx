import { createContext, useContext } from 'react'
import type { Workspace } from '@/api/client'

export const WorkspaceContext = createContext<Workspace | null>(null)

export function useWorkspace(): Workspace {
  const w = useContext(WorkspaceContext)
  if (!w) throw new Error('useWorkspace outside the app layout')
  return w
}

export function can(w: Workspace, permission: string): boolean {
  return w.permissions?.includes(permission) ?? false
}

export const keys = {
  me: ['me'] as const,
  workspace: (id: string) => ['ws', id] as const,
  summary: (id: string) => ['ws', id, 'summary'] as const,
  invoices: (id: string, filter?: object) => ['ws', id, 'invoices', filter ?? {}] as const,
  invoice: (id: string, invoiceId: string) => ['ws', id, 'invoice', invoiceId] as const,
  clients: (id: string, q?: string) => ['ws', id, 'clients', q ?? ''] as const,
  client: (id: string, clientId: string) => ['ws', id, 'client', clientId] as const,
  items: (id: string, q?: string) => ['ws', id, 'items', q ?? ''] as const,
  item: (id: string, itemId: string) => ['ws', id, 'item', itemId] as const,
}
