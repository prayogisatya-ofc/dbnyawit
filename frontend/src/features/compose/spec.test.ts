import { describe, expect, it } from 'vitest'
import type { ObjectRef, Relation, Spec, Structure } from '../../bindings/api'
import { addTable, empty, firstPicks, offers, removeTable, story, titles, toggle, tokens } from './spec'

const ref = (name: string): ObjectRef => ({ database: 'toko', schema: '', name, kind: 'table' })
const rel = (from: string, column: string, to: string): Relation => ({ name: `fk_${from}_${column}`, from: ref(from), columns: [column], to: ref(to), refColumns: ['id'], onDelete: 'RESTRICT' })
const relations = [rel('orders', 'customer_id', 'customers'), rel('items', 'order_id', 'orders'), rel('customers', 'boss_id', 'customers')]
const chain = (): Spec => {
  let s = addTable(empty('toko'), { ref: ref('orders'), left: 0, on: [], keep: false }, ['id', 'total'])
  s = addTable(s, { ref: ref('customers'), left: 0, on: [{ left: 'customer_id', right: 'id' }], keep: true }, ['name'])
  s = addTable(s, { ref: ref('customers'), left: 1, on: [{ left: 'boss_id', right: 'id' }], keep: true }, ['name'])
  return addTable(s, { ref: ref('items'), left: 0, on: [{ left: 'id', right: 'order_id' }], keep: false }, ['item'])
}

describe('query builder', () => {
  it('offers what a foreign key connects, from both sides, and not what is in use', () => {
    const one = addTable(empty('toko'), { ref: ref('orders'), left: 0, on: [], keep: false }, [])
    expect(offers(one, relations).map((o) => [o.ref.name, o.on])).toEqual([['customers', [{ left: 'customer_id', right: 'id' }]], ['items', [{ left: 'id', right: 'order_id' }]]])
    const two = addTable(one, { ref: ref('customers'), left: 0, on: [{ left: 'customer_id', right: 'id' }], keep: true }, [])
    // the way back to orders is the same key; the two ends of the boss key are not
    expect(offers(two, relations).map((o) => [o.left, o.ref.name, o.on[0]!.left])).toEqual([[0, 'items', 'id'], [1, 'customers', 'boss_id'], [1, 'customers', 'id']])
  })
  it('removes a table with everything that hangs on it', () => {
    const s = { ...chain(), sort: 4, filters: [{ table: 1, column: 'name', op: 'eq' as const, value: 'x', value2: '' }, { table: 3, column: 'item', op: 'eq' as const, value: 'y', value2: '' }] }
    const r = removeTable(s, 1)
    expect(r.tables.map((t) => [t.ref.name, t.left])).toEqual([['orders', 0], ['items', 0]])
    expect(r.picks).toEqual([{ table: 0, column: 'id', agg: '' }, { table: 0, column: 'total', agg: '' }, { table: 1, column: 'item', agg: '' }])
    expect(r.filters.map((f) => [f.table, f.column])).toEqual([[1, 'item']])
    expect(r.sort).toBe(2)
    expect(removeTable({ ...s, sort: 2 }, 1).sort).toBe(-1)
    expect(removeTable(s, 0)).toEqual(empty('toko'))
  })
  it('keeps picks in column order and the sort on its column', () => {
    const s = { ...chain(), sort: 2 }
    const t = toggle(s, 0, 'status', ['id', 'status', 'total'])
    expect(t.picks.slice(0, 4).map((p) => p.column)).toEqual(['id', 'status', 'total', 'name'])
    expect(t.sort).toBe(3)
    expect(toggle(t, 0, 'status', ['id', 'status', 'total'])).toEqual(s)
    expect(toggle(s, 1, 'name', ['id', 'name']).sort).toBe(-1)
  })
  it('names twins and tells the story', () => {
    expect(titles(chain())).toEqual(['orders', 'customers', 'customers (2)', 'items'])
    expect(story(chain()).slice(0, 3)).toEqual(['Mulai dari orders.', 'Tempelkan customers ke orders. orders yang tidak punya customers tetap tampil.', 'Tempelkan customers (2) ke customers. customers yang tidak punya customers (2) tetap tampil.'])
  })
  it('names the database of a table from elsewhere', () => {
    const s = addTable(chain(), { ref: { ...ref('customers'), database: 'arsip' }, left: 1, on: [{ left: 'id', right: 'id' }], keep: true }, [])
    expect(titles(s)).toEqual(['orders', 'customers', 'customers (2)', 'items', 'arsip.customers'])
    expect(story(s).some((x) => x.includes('Tabel dari arsip'))).toBe(true)
    expect(story(chain()).some((x) => x.includes('lengkap'))).toBe(false)
  })
  it('ticks a name-like column of a joined table', () => {
    const c = (name: string, kind: string) => ({ name, kind }) as Structure['columns'][number]
    const st = { key: ['code'], foreignKeys: [], columns: [c('code', 'text'), c('age', 'integer'), c('name', 'text')] } as unknown as Structure
    expect(firstPicks(st, true)).toEqual(['name'])
    expect(firstPicks(st, false)).toEqual(['code', 'age', 'name'])
  })
  it('colours keywords, not the text in quotes', () => {
    const sql = "SELECT o.id AS `FROM x`\nFROM t AS o\nWHERE a = 'it''s FROM \\' me' AND b = N'x';"
    const t = tokens(sql)
    expect(t.map((x) => x.text).join('')).toBe(sql)
    expect(t.filter((x) => x.kind === 'kw').map((x) => x.text)).toEqual(['SELECT', 'AS', 'FROM', 'AS', 'WHERE', 'AND'])
    expect(t.filter((x) => x.kind === 'str').map((x) => x.text)).toEqual(["'it''s FROM \\' me'", "N'x'"])
  })
})
