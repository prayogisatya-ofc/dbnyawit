import type { Cell, Change, EditValue, Structure } from '../../bindings/api'

/** Unsaved changes of one loaded page. Rows are addressed by their position in the grid. */
export interface Edits {
  changed: Map<number, { row: Cell[]; set: Map<number, string | null> }>
  deleted: Map<number, Cell[]>
  added: Map<number, string | null>[] // column index to value; a missing column uses its default
}
export const none = (): Edits => ({ changed: new Map(), deleted: new Map(), added: [] })
export const count = (e: Edits) => e.added.length + e.deleted.size + [...e.changed.keys()].filter((r) => !e.deleted.has(r)).length
const clone = (e: Edits): Edits => ({ changed: new Map([...e.changed].map(([k, v]) => [k, { row: v.row, set: new Map(v.set) }])), deleted: new Map(e.deleted), added: e.added.map((m) => new Map(m)) })

export function setCell(e: Edits, base: number, row: number, col: number, text: string | null, loaded: Cell[] | undefined): Edits {
  const n = clone(e)
  if (row >= base) n.added[row - base]?.set(col, text)
  else if (loaded) {
    const c = n.changed.get(row) ?? { row: loaded, set: new Map() }
    if (loaded[col] === text) c.set.delete(col)
    else c.set.set(col, text)
    if (c.set.size) n.changed.set(row, c)
    else n.changed.delete(row)
  }
  return n
}
export function removeRows(e: Edits, base: number, rows: number[], loaded: (r: number) => Cell[] | undefined): Edits {
  const n = clone(e)
  for (const r of rows) {
    const v = r < base ? loaded(r) : undefined
    if (v) n.deleted.set(r, v)
  }
  n.added = n.added.filter((_, i) => !rows.includes(base + i))
  return n
}
export function revert(e: Edits, base: number, rows: number[]): Edits {
  const n = clone(e)
  for (const r of rows) { n.changed.delete(r); n.deleted.delete(r) }
  n.added = n.added.filter((_, i) => !rows.includes(base + i))
  return n
}

/** Shortened values are left out of the originals; the backend checks what is there. */
const originals = (st: Structure, row: Cell[]): EditValue[] =>
  st.columns.flatMap((c, i) => { const v = row[i]; return v === undefined || (v !== null && typeof v === 'object') ? [] : [{ column: c.name, text: v }] })
const values = (st: Structure, m: Map<number, string | null>): EditValue[] => [...m].sort(([a], [b]) => a - b).map(([i, text]) => ({ column: st.columns[i]!.name, text }))

/** Deletes come first so that a freed key can be used again, then updates, then inserts. */
export function toChanges(e: Edits, st: Structure): Change[] {
  return [
    ...[...e.deleted.values()].map((row): Change => ({ kind: 'delete', original: originals(st, row), set: [] })),
    ...[...e.changed].filter(([r]) => !e.deleted.has(r)).map(([, c]): Change => ({ kind: 'update', original: originals(st, c.row), set: values(st, c.set) })),
    ...e.added.map((m): Change => ({ kind: 'insert', original: [], set: values(st, m) })),
  ]
}
