import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

export type Schemas = components['schemas']
export type Workspace = Schemas['Workspace']
export type Invoice = Schemas['Invoice']
export type InvoiceSummary = Schemas['InvoiceSummary']
export type InvoiceStatus = Schemas['InvoiceStatus']
export type Client = Schemas['Client']
export type Item = Schemas['Item']

// Every call goes to the BFF, which attaches the session token and forwards to the API.
export const api = createClient<paths>({ baseUrl: '/api' })

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message)
  }
}

type Result<T> = { data?: T; error?: unknown; response: Response }

export async function call<T>(p: Promise<Result<T>>): Promise<T> {
  const { data, error, response } = await p
  if (response.ok) return data as T
  const e = (error as { error?: { code?: string; message?: string; fields?: Record<string, string> } } | undefined)?.error
  if (response.status === 401 && typeof window !== 'undefined' && !window.location.pathname.startsWith('/login')) {
    const next = window.location.pathname + window.location.search
    window.location.assign(`/login?next=${encodeURIComponent(next)}`)
  }
  throw new ApiError(response.status, e?.code ?? 'error', e?.message ?? response.statusText, e?.fields)
}

const storageKey = 'workspace'

export function storedWorkspace(): string | null {
  return typeof localStorage === 'undefined' ? null : localStorage.getItem(storageKey)
}

export function storeWorkspace(id: string) {
  localStorage.setItem(storageKey, id)
}

// The API re-checks membership on every request; the header only says which of the
// caller's workspaces they are acting in.
export function ws(id: string) {
  return { 'X-Workspace-ID': id }
}
