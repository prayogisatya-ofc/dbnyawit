import { expect, it } from 'vitest'
import type { Structure } from '../../bindings/api'
import { count, none, removeRows, revert, setCell, toChanges } from './edits'

const st = { columns: [{ name: 'id' }, { name: 'a' }, { name: 'big' }] } as unknown as Structure
const row = ['1', null, { p: 'xx', n: 9000 }]

it('builds deletes, updates and inserts from what the user saw', () => {
  let e = setCell(none(), 2, 0, 1, 'new', row)
  e = removeRows(e, 2, [1], () => ['2', '', 'z'])
  e = { ...e, added: [new Map([[1, null]])] }
  expect(count(e)).toBe(3)
  expect(toChanges(e, st)).toEqual([
    { kind: 'delete', original: [{ column: 'id', text: '2' }, { column: 'a', text: '' }, { column: 'big', text: 'z' }], set: [] },
    { kind: 'update', original: [{ column: 'id', text: '1' }, { column: 'a', text: null }], set: [{ column: 'a', text: 'new' }] },
    { kind: 'insert', original: [], set: [{ column: 'a', text: null }] },
  ])
})
it('forgets a change that restores the old value, and undoes rows', () => {
  let e = setCell(none(), 2, 0, 1, '', row)
  expect(count(e)).toBe(1)
  e = setCell(e, 2, 0, 1, null, row)
  expect(count(e)).toBe(0)
  e = removeRows(setCell(none(), 2, 0, 1, 'q', row), 2, [0], () => row)
  expect(count(e)).toBe(1)
  expect(count(revert(e, 2, [0]))).toBe(0)
})
