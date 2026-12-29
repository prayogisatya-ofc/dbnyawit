import { describe, expect, it } from 'vitest'
import { cellText, duration, inRange, prettyJson, rowsText, tsv } from './cells'

describe('cell display', () => {
  it('keeps NULL, empty text and the word NULL apart', () => {
    expect(cellText(null)).toBe('NULL')
    expect(cellText('')).toBe('')
    expect(cellText({ p: 'abc', n: 9000 })).toBe('abc…')
    expect(cellText('a\r\nb')).toBe('a ↵ b')
  })
  it('never rounds numbers when formatting JSON', () => {
    expect(prettyJson('{"n":9007199254740993,"d":1.10,"s":"a\\"{,","e":{},"l":[1,2]}')).toBe('{\n  "n": 9007199254740993,\n  "d": 1.10,\n  "s": "a\\"{,",\n  "e": {},\n  "l": [\n    1,\n    2\n  ]\n}')
    expect(prettyJson('{broken')).toBeNull()
  })
  it('copies as tab separated text', () => {
    expect(tsv([['a\tb', null, 'x"y'], ['', '1', '2']], ['h1', 'h2', 'h3'])).toBe('h1\th2\th3\n"a\tb"\tNULL\t"x""y"\n\t1\t2')
    expect(tsv([['a\tb']], null)).toBe('a\tb')
  })
  it('selects a rectangle in any direction', () => {
    const s = { r0: 5, c0: 3, r1: 2, c1: 1 }
    expect([inRange(s, 2, 1), inRange(s, 5, 3), inRange(s, 6, 2), inRange(s, 3, 0)]).toEqual([true, true, false, false])
  })
  it('formats durations and counts', () => {
    expect([duration(3.21), duration(250), duration(1500), duration(125000), rowsText(1), rowsText(0)]).toEqual(['3,2 ms', '250 ms', '1,50 dtk', '2 mnt 5 dtk', '1 baris', '0 baris'])
  })
})
