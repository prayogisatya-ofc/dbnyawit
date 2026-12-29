import { describe, expect, it } from 'vitest'
import { quoteIfNeeded, sources } from './complete'
import { essence, formatSql } from './format'

describe('formatter', () => {
  it('keeps literals, comments and quoted names', async () => {
    const src = "select a,'it''s  a;  b' as x, `we  ird` from t where a='-- no' -- keep  me\nand b=1 /* c */"
    const r = await formatSql(src, 'mysql', 2)
    expect(r).toContain("'it''s  a;  b'")
    expect(r).toContain('-- keep  me')
    expect(r.split('\n').length).toBeGreaterThan(4)
    expect(essence(r, 'mysql')).toBe(essence(src, 'mysql'))
  })
  it('keeps baris GOs and never makes new ones', async () => {
    expect(await formatSql('select 1\nGO\nselect [a  b] from t\ngo 2', 'sqlserver', 4)).toMatch(/1\nGO\n[\s\S]*\[a {2}b\][\s\S]*\ngo 2$/)
    await expect(formatSql('select go from t', 'sqlserver', 4)).rejects.toThrow(/baris GO/)
  })
  it('refuses what it cannot parse', async () => {
    await expect(formatSql("select 'open", 'mysql', 2)).rejects.toThrow()
    await expect(formatSql('DELIMITER //\nselect 1//', 'mysql', 2)).rejects.toThrow(/DELIMITER/)
  })
  it('sees changes that matter', () => {
    expect(essence('a b', 'mysql')).not.toBe(essence('ab', 'mysql'))
    expect(essence('-- x\nselect 1', 'mysql')).not.toBe(essence('-- x select 1', 'mysql'))
    expect(essence("select 'a  b'", 'mysql')).not.toBe(essence("select 'a b'", 'mysql'))
  })
})

describe('completion', () => {
  it('finds tables and aliases', () => {
    expect(sources("SELECT * FROM shop.`my orders` AS o JOIN [dbo].[c] cc ON 1=1 LEFT JOIN d WHERE x = 'from fake f' -- from nope")).toEqual([
      { parts: ['shop', 'my orders'], alias: 'o' }, { parts: ['dbo', 'c'], alias: 'cc' }, { parts: ['d'], alias: '' }])
  })
  it('quotes only what needs it', () => {
    expect([quoteIfNeeded('name', 'mysql'), quoteIfNeeded('my col', 'mysql'), quoteIfNeeded('a]b', 'sqlserver'), quoteIfNeeded('order', 'sqlserver')]).toEqual(['name', '`my col`', '[a]]b]', '[order]'])
  })
})
