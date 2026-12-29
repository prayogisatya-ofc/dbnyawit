import { expect, it } from 'vitest'
import type { Cell, Column } from '../../bindings/api'
import { shared, suggest } from './rowKey'

const col = (name: string, x: Partial<Column> = {}) => ({ name, matchable: true, identity: false, ...x }) as Column

it('counts rows that a key cannot tell apart', () => {
  const rows: Cell[][] = [['1', 'a'], ['1', 'b'], ['2', null], ['2', null], ['3', { p: 'x', n: 9000 }]]
  expect(shared(rows, [0])).toBe(4)
  expect(shared(rows, [0, 1])).toBe(3)
  expect(shared(rows, [])).toBe(5)
  expect(shared([['a,b', 'c'], ['a', 'b,c'], [null, 'x'], ['null', 'x']], [0, 1])).toBe(0)
})
it('proposes the smallest sensible key', () => {
  const rows: Cell[][] = [['x', '1', null], ['x', '2', 'q']]
  expect(suggest([col('a'), col('b'), col('c')], rows)).toEqual(['b'])
  expect(suggest([col('a'), col('b', { matchable: false }), col('c')], rows)).toEqual(['a', 'c'])
  expect(suggest([col('a'), col('b'), col('c', { identity: true })], rows)).toEqual(['c'])
  // One row proves nothing about any single column.
  expect(suggest([col('a'), col('b')], [['x', '1']])).toEqual(['a', 'b'])
  expect(suggest([col('a'), col('b')], [['x', { p: 'y', n: 9000 }], ['x', '1']])).toEqual(['a'])
})
