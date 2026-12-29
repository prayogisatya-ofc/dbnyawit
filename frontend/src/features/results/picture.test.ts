import { describe, expect, it } from 'vitest'
import { fit, oneLine } from './picture'

describe('picture of rows', () => {
  const measure = (s: string) => [...s].length * 10
  it('shortens only what does not fit', () => {
    expect(fit('Ani', 30, measure)).toBe('Ani')
    expect(fit('Ani Wijaya', 60, measure)).toBe('Ani W…')
    expect(fit('Ani  Wijaya', 60, measure)).toBe('Ani…')
    expect(fit('🌾🌾🌾🌾', 30, measure)).toBe('🌾🌾…')
  })
  it('keeps values as they are, on one line', () => {
    expect(oneLine(null)).toBe('–')
    expect(oneLine('')).toBe('')
    expect(oneLine('9007199254740993.10')).toBe('9007199254740993.10')
    expect(oneLine('satu\r\ndua\ttiga')).toBe('satu dua tiga')
  })
})
