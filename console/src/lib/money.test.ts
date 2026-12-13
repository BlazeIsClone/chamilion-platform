import { describe, expect, it } from 'vitest'
import { formatMoney, parseMoney, toMajorString } from './money'

describe('parseMoney', () => {
  it.each([
    ['1500', 'LKR', 150000],
    ['1,500.5', 'LKR', 150050],
    ['0.10', 'USD', 10],
    ['  25 000.00 ', 'LKR', 2500000],
    ['.5', 'LKR', null],
    ['1.234', 'LKR', null],
    ['-1', 'LKR', null],
    ['abc', 'LKR', null],
    ['1500', 'JPY', 1500],
    ['1500.5', 'JPY', null],
  ])('%s %s -> %s', (input, currency, want) => {
    expect(parseMoney(input, currency)).toBe(want)
  })
})

describe('toMajorString', () => {
  it('round-trips with parseMoney', () => {
    for (const minor of [0, 5, 99, 100, 150050, 123456789]) {
      expect(parseMoney(toMajorString(minor, 'LKR'), 'LKR')).toBe(minor)
    }
    expect(toMajorString(5, 'LKR')).toBe('0.05')
    expect(toMajorString(1500, 'JPY')).toBe('1500')
  })
})

describe('formatMoney', () => {
  it('shows the currency and two decimals', () => {
    expect(formatMoney(150050, 'USD')).toMatch(/1,500\.50/)
  })
})
