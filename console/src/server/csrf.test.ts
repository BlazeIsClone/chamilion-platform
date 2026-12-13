import { describe, expect, it } from 'vitest'
import { sameOrigin } from './csrf.server'

const url = 'https://app.example.test'
const req = (method: string, headers: Record<string, string>) => new Request(`${url}/api/v1/clients`, { method, headers })

describe('sameOrigin', () => {
  it('lets reads through', () => {
    expect(sameOrigin(req('GET', { 'sec-fetch-site': 'cross-site' }), url)).toBe(true)
  })
  it('refuses cross-site writes', () => {
    expect(sameOrigin(req('POST', { 'sec-fetch-site': 'cross-site' }), url)).toBe(false)
    expect(sameOrigin(req('POST', { 'sec-fetch-site': 'same-site' }), url)).toBe(false)
    expect(sameOrigin(req('DELETE', { origin: 'https://evil.test' }), url)).toBe(false)
    expect(sameOrigin(req('POST', {}), url)).toBe(false)
  })
  it('accepts same-origin writes', () => {
    expect(sameOrigin(req('POST', { 'sec-fetch-site': 'same-origin' }), url)).toBe(true)
    expect(sameOrigin(req('PATCH', { origin: url }), url)).toBe(true)
  })
})
