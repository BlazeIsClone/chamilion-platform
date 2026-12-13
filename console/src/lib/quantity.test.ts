import { describe, expect, it } from 'vitest'
import { formatQuantity, lineAmount, parseQuantity, stepQuantity, withUnit } from './quantity'

describe('parseQuantity', () => {
  it('reads up to three decimals exactly', () => {
    expect(parseQuantity('1')).toBe(1000)
    expect(parseQuantity('1.5')).toBe(1500)
    expect(parseQuantity(' 0.125 ')).toBe(125)
    expect(parseQuantity('2.')).toBe(2000)
    expect(parseQuantity('1000000')).toBe(1_000_000_000)
  })
  it('rejects zero, signs, exponents and too many decimals', () => {
    for (const s of ['', '0', '0.000', '-1', '+1', '1e3', '1.2345', '.5', '1,5', '1000000.001', 'abc']) {
      expect(parseQuantity(s), s).toBeNull()
    }
  })
})

describe('formatQuantity', () => {
  it('drops trailing zeros', () => {
    expect(formatQuantity(1000)).toBe('1')
    expect(formatQuantity(1500)).toBe('1.5')
    expect(formatQuantity(2050)).toBe('2.05')
    expect(formatQuantity(125)).toBe('0.125')
  })
})

describe('lineAmount', () => {
  it('rounds half-up like the server', () => {
    expect(lineAmount(1500, 3333)).toBe(5000)
    expect(lineAmount(2250, 33333)).toBe(74999)
    expect(lineAmount(100, 5)).toBe(1)
    expect(lineAmount(333, 1)).toBe(0)
  })
  it('stays exact past 2^53', () => {
    expect(lineAmount(1_000_000_000, 1_000_000_000_000)).toBe(1e18)
  })
})

describe('stepQuantity', () => {
  it('steps by one and never below one', () => {
    expect(stepQuantity('1.5', 1)).toBe('2.5')
    expect(stepQuantity('2.5', -1)).toBe('1.5')
    expect(stepQuantity('1', -1)).toBe('1')
    expect(stepQuantity('0.5', -1)).toBe('0.5')
    expect(stepQuantity('', 1)).toBe('1')
  })
})

it('withUnit', () => {
  expect(withUnit(1500, 'hrs')).toBe('1.5 hrs')
  expect(withUnit(2000, '')).toBe('2')
})
