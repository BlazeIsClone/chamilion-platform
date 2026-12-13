import { describe, expect, it } from 'vitest'
import { upstreamURL } from './proxy.server'

const e = { apiURL: 'http://api.internal:8080' }
const req = (path: string) => new Request(`https://app.example.test/api/${path}`)
const url = (splat: string, path = splat) => upstreamURL(e, req(path), splat)?.toString() ?? null

describe('upstreamURL', () => {
  it('forwards API paths with their query', () => {
    expect(url('v1/invoices', 'v1/invoices?status=paid')).toBe('http://api.internal:8080/v1/invoices?status=paid')
    expect(url('config')).toBe('http://api.internal:8080/config')
  })
  it('refuses anything outside /v1 and /config', () => {
    for (const s of ['healthz', 'v1/../healthz', 'v1/%2e%2e/healthz', '/v1/me', 'v1/me?x', 'v1/me#x', '', 'v1', '//evil.test/v1/me']) {
      expect(url(s), s).toBeNull()
    }
  })
})
