import type { Cell, Column } from '../../bindings/api'

const long = (v: Cell | undefined) => v === undefined || (v !== null && typeof v === 'object')

/** Counts loaded rows that share these columns with another row; rows with a shortened value count as shared. */
export function shared(rows: Cell[][], cols: number[]): number {
  if (!cols.length) return rows.length
  const seen = new Map<string, number>()
  let bad = 0
  for (const r of rows) {
    if (cols.some((c) => long(r[c]))) { bad++; continue }
    const k = JSON.stringify(cols.map((c) => r[c]))
    seen.set(k, (seen.get(k) ?? 0) + 1)
  }
  for (const n of seen.values()) if (n > 1) bad += n
  return bad
}

/** Proposes a key: a numbered column, else one column without repeats or NULL, else all of them. */
export function suggest(columns: Column[], rows: Cell[][]): string[] {
  const usable = columns.map((c, i) => ({ c, i })).filter(({ c }) => c.matchable)
  const numbered = usable.find(({ c }) => c.identity)
  if (numbered) return [numbered.c.name]
  const one = rows.length > 1 && usable.find(({ i }) => rows.every((r) => r[i] !== null) && shared(rows, [i]) === 0)
  if (one) return [one.c.name]
  return usable.filter(({ i }) => rows.every((r) => !long(r[i]))).map(({ c }) => c.name)
}
