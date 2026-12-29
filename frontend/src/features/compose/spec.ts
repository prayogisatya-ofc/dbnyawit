import type { Agg, Column, ObjectRef, Relation, Spec, SpecTable, Structure } from '../../bindings/api'

export const empty = (database: string): Spec => ({ database, tables: [], picks: [], filters: [], sort: -1, desc: false, limit: 100 })
export const sameRef = (a: ObjectRef, b: ObjectRef) => a.database === b.database && a.schema === b.schema && a.name === b.name

/** Names for people: with the database when it is not the one the query runs in. The same table twice gets a number. */
export function titles(s: Pick<Spec, 'tables' | 'database'>): string[] {
  const seen = new Map<string, number>()
  return s.tables.map(({ ref }) => {
    const name = ref.database === s.database ? ref.name : `${ref.database}.${ref.name}`
    const n = (seen.get(name) ?? 0) + 1
    seen.set(name, n)
    return n > 1 ? `${name} (${n})` : name
  })
}

/** Ticks what is worth seeing first: a small first table whole, of a joined one its name-like column. */
export function firstPicks(st: Structure, joined: boolean): string[] {
  if (!joined) return st.columns.slice(0, 8).map((c) => c.name)
  const key = new Set([...st.key, ...st.foreignKeys.flatMap((f) => f.columns)])
  const text = st.columns.find((c) => c.kind === 'text' && !key.has(c.name)) ?? st.columns.find((c) => !key.has(c.name)) ?? st.columns[0]
  return text ? [text.name] : []
}

export function addTable(s: Spec, t: SpecTable, columns: string[]): Spec {
  const at = s.tables.length
  return { ...s, tables: [...s.tables, t], picks: [...s.picks, ...columns.map((column) => ({ table: at, column, agg: '' as Agg }))] }
}

/** Takes a table out, and every table that hangs on it. */
export function removeTable(s: Spec, at: number): Spec {
  const gone = new Set([at])
  s.tables.forEach((t, i) => { if (i > 0 && gone.has(t.left)) gone.add(i) })
  if (at === 0) return empty(s.database)
  const to = new Map<number, number>()
  s.tables.forEach((_, i) => { if (!gone.has(i)) to.set(i, to.size) })
  const sorted = s.picks[s.sort]
  const picks = s.picks.filter((p) => !gone.has(p.table))
  return {
    ...s, tables: s.tables.filter((_, i) => !gone.has(i)).map((t, i) => (i ? { ...t, left: to.get(t.left)! } : t)),
    picks: picks.map((p) => ({ ...p, table: to.get(p.table)! })), filters: s.filters.filter((f) => !gone.has(f.table)).map((f) => ({ ...f, table: to.get(f.table)! })),
    sort: sorted ? picks.indexOf(sorted) : -1,
  }
}

/** Ticks or unticks a column. Picks stay in the order of tables and columns. */
export function toggle(s: Spec, table: number, column: string, order: string[]): Spec {
  const sorted = s.picks[s.sort]
  const has = s.picks.some((p) => p.table === table && p.column === column)
  const picks = has ? s.picks.filter((p) => p.table !== table || p.column !== column)
    : [...s.picks, { table, column, agg: '' as Agg }].sort((a, b) => a.table - b.table || (a.table === table ? order.indexOf(a.column) - order.indexOf(b.column) : 0))
  return { ...s, picks, sort: sorted ? picks.indexOf(sorted) : -1 }
}

export interface Offer { left: number; ref: ObjectRef; on: { left: string; right: string }[] }
/** Tables that a foreign key connects to one already chosen, without the joins in use. */
export function offers(s: Spec, relations: Relation[]): Offer[] {
  const out: Offer[] = []
  const used = (o: Offer) => s.tables.some((t, i) => i > 0 && (
    (t.left === o.left && sameRef(t.ref, o.ref) && JSON.stringify(t.on) === JSON.stringify(o.on)) ||
    // the same key, seen from the table that was added through it
    (i === o.left && sameRef(s.tables[t.left]!.ref, o.ref) && JSON.stringify(t.on.map((p) => ({ left: p.right, right: p.left }))) === JSON.stringify(o.on))))
  s.tables.forEach((t, left) => {
    for (const r of relations) {
      if (sameRef(r.from, t.ref)) out.push({ left, ref: r.to, on: r.columns.map((c, i) => ({ left: c, right: r.refColumns[i]! })) })
      if (sameRef(r.to, t.ref)) out.push({ left, ref: r.from, on: r.refColumns.map((c, i) => ({ left: c, right: r.columns[i]! })) })
    }
  })
  return out.filter((o) => !used(o))
}

export const AGGS: [Agg, string][] = [['', 'tampilkan'], ['count', 'hitung ada berapa'], ['sum', 'jumlahkan'], ['avg', 'rata-rata'], ['min', 'paling kecil'], ['max', 'paling besar']]
export const aggsFor = (c: Column) => AGGS.filter(([a]) => (a !== 'sum' && a !== 'avg') || c.kind === 'integer' || c.kind === 'decimal' || c.kind === 'float')

/** The query in plain words, one sentence per step. */
export function story(s: Spec): string[] {
  if (!s.tables.length) return []
  const n = titles(s), sum = s.picks.some((p) => p.agg), plain = s.picks.filter((p) => !p.agg)
  const out = [`Mulai dari ${n[0]}.`]
  s.tables.forEach((t, i) => {
    if (i) out.push(t.keep ? `Tempelkan ${n[i]} ke ${n[t.left]}. ${n[t.left]} yang tidak punya ${n[i]} tetap tampil.` : `Tempelkan ${n[i]} ke ${n[t.left]}. Cuma yang punya pasangan yang tampil.`)
  })
  if (s.filters.length) out.push(`Saring: cuma baris yang memenuhi ${s.filters.length === 1 ? 'saringannya' : `${s.filters.length} saringan sekaligus`}.`)
  if (sum) out.push(plain.length ? `Ringkas per ${plain.map((p) => p.column).join(', ')}.` : 'Ringkas semuanya jadi satu baris.')
  const far = [...new Set(s.tables.map((t) => t.ref.database).filter((d) => d !== s.database))]
  if (far.length) out.push(`Jalankan dari database ${s.database}. Tabel dari ${far.join(', ')} ikut lewat namanya yang lengkap.`)
  const by = s.picks[s.sort]
  if (by) out.push(`Urutkan dari ${by.column} yang paling ${s.desc ? 'besar' : 'kecil'}.`)
  if (s.limit) out.push(`Ambil paling banyak ${s.limit.toLocaleString('id-ID')} baris.`)
  return out
}

/** Splits SQL into plain text, keywords and strings, for colours only. */
export function tokens(sql: string): { text: string; kind: '' | 'kw' | 'str' }[] {
  const out: { text: string; kind: '' | 'kw' | 'str' }[] = []
  let at = 0
  for (const m of sql.matchAll(/(N?'(?:[^'\\]|''|\\.)*'|`(?:[^`]|``)*`|\[(?:[^\]]|\]\])*\])|\b(SELECT|TOP|FROM|LEFT JOIN|INNER JOIN|ON|WHERE|AND|GROUP BY|ORDER BY|DESC|LIMIT|AS|IS NOT NULL|IS NULL|LIKE|ESCAPE|BETWEEN|COUNT|SUM|AVG|MIN|MAX)\b/g)) {
    if (m.index > at) out.push({ text: sql.slice(at, m.index), kind: '' })
    out.push({ text: m[0], kind: m[2] ? 'kw' : /^N?'/.test(m[0]) ? 'str' : '' })
    at = m.index + m[0].length
  }
  if (at < sql.length) out.push({ text: sql.slice(at), kind: '' })
  return out
}
