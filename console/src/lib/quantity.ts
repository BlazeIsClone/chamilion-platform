// Quantities count thousandths, exactly like the API (decision 0007): 1.5 hours is 1500.
// Parsing works on the text, never through floating point.

export const MAX_QUANTITY = 1_000_000_000

export function parseQuantity(input: string): number | null {
  const m = /^(\d+)(?:\.(\d{0,3}))?$/.exec(input.trim())
  if (!m) return null
  const q = Number(m[1]) * 1000 + Number((m[2] ?? '').padEnd(3, '0'))
  return q > 0 && q <= MAX_QUANTITY ? q : null
}

export function formatQuantity(thousandths: number): string {
  const whole = Math.floor(thousandths / 1000)
  const frac = thousandths % 1000
  return frac === 0 ? String(whole) : `${whole}.${String(frac).padStart(3, '0').replace(/0+$/, '')}`
}

// The same half-up rounding as the server. BigInt because quantity x price can pass 2^53.
export function lineAmount(thousandths: number, unitPriceMinor: number): number {
  return Number((BigInt(thousandths) * BigInt(unitPriceMinor) + 500n) / 1000n)
}

export function stepQuantity(input: string, delta: 1 | -1): string {
  const q = parseQuantity(input) ?? 0
  const next = q + delta * 1000
  return formatQuantity(next >= 1000 ? next : delta > 0 ? 1000 : q || 1000)
}

export function withUnit(thousandths: number, unit: string): string {
  return unit ? `${formatQuantity(thousandths)} ${unit}` : formatQuantity(thousandths)
}
