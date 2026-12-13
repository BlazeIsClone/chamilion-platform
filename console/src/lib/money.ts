// Amounts travel as integer minor units (decision 0005). Parsing works on the digits as a
// string, never through floating point, so "0.1" + "0.2" style errors cannot creep in.

export function fractionDigits(currency: string): number {
  try {
    return new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2
  } catch {
    return 2
  }
}

export function formatMoney(minor: number, currency: string): string {
  const digits = fractionDigits(currency)
  const major = minor / 10 ** digits
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency, minimumFractionDigits: digits }).format(major)
  } catch {
    return `${currency} ${major.toFixed(digits)}`
  }
}

// Plain number without the currency symbol, for input fields.
export function toMajorString(minor: number, currency: string): string {
  const digits = fractionDigits(currency)
  const sign = minor < 0 ? '-' : ''
  const abs = Math.abs(minor).toString().padStart(digits + 1, '0')
  return digits === 0 ? sign + abs : `${sign}${abs.slice(0, -digits)}.${abs.slice(-digits)}`
}

export function parseMoney(input: string, currency: string): number | null {
  const s = input.replace(/[,\s]/g, '')
  const digits = fractionDigits(currency)
  const m = /^(\d+)(?:\.(\d*))?$/.exec(s)
  if (!m) return null
  const frac = m[2] ?? ''
  if (frac.length > digits) return null
  const minor = Number(m[1] + frac.padEnd(digits, '0'))
  return Number.isSafeInteger(minor) ? minor : null
}
