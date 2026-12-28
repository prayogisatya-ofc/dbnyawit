import type { Structure } from '../../bindings/api'

export const W = 230, ROW = 18, HEAD = 26, GAP_X = 90, GAP_Y = 28
export interface Line { name: string; type: string; mark: string }
export interface Box { name: string; x: number; y: number; h: number; lines: Line[]; more: number }
export interface Edge { from: string; to: string; label: string; path: string }
export interface Layout { boxes: Box[]; edges: Edge[]; width: number; height: number }

const MAX = 14

/** Places referenced tables left of the tables that point to them. Only real foreign keys become lines. */
export function layout(tables: Structure[]): Layout {
  const by = new Map(tables.map((t) => [t.ref.name, t]))
  const links = tables.flatMap((t) => t.foreignKeys.filter((f) => by.has(f.refTable) && (f.refSchema === t.ref.schema || f.refSchema === t.ref.database)).map((f) => ({ from: t.ref.name, to: f.refTable, label: `${f.name}: ${f.columns.join(', ')} → ${f.refColumns.join(', ')}`, column: f.columns[0]! })))
  const depth = new Map<string, number>()
  const level = (n: string, seen: Set<string>): number => {
    const known = depth.get(n)
    if (known !== undefined) return known
    if (seen.has(n)) return 0 // a cycle
    const d = Math.max(-1, ...links.filter((l) => l.from === n && l.to !== n).map((l) => level(l.to, new Set([...seen, n])))) + 1
    depth.set(n, d)
    return d
  }
  tables.forEach((t) => level(t.ref.name, new Set()))
  const linked = new Set(links.flatMap((l) => [l.from, l.to]))
  const boxes: Box[] = []
  const sized = (t: Structure): Box => {
    const pk = new Set(t.indexes.find((i) => i.primary)?.columns), fk = new Set(t.foreignKeys.flatMap((f) => f.columns))
    const lines = t.columns.map((c) => ({ name: c.name, type: c.type, mark: [pk.has(c.name) && 'PK', fk.has(c.name) && 'FK'].filter(Boolean).join(' ') })).sort((a, b) => Number(!!b.mark) - Number(!!a.mark))
    const more = Math.max(0, lines.length - MAX)
    return { name: t.ref.name, x: 0, y: 0, lines: lines.slice(0, MAX), more, h: HEAD + (Math.min(lines.length, MAX) + (more ? 1 : 0)) * ROW + 6 }
  }
  let x = 0, height = 0
  const place = (list: Structure[]) => {
    let y = 0
    for (const t of list) {
      const b = sized(t)
      if (y > 0 && y + b.h > 1100) { x += W + GAP_X; y = 0 }
      b.x = x
      b.y = y
      y += b.h + GAP_Y
      height = Math.max(height, y)
      boxes.push(b)
    }
    if (list.length) x += W + GAP_X
  }
  const levels = Math.max(0, ...depth.values())
  for (let d = 0; d <= levels; d++) place(tables.filter((t) => linked.has(t.ref.name) && depth.get(t.ref.name) === d))
  place(tables.filter((t) => !linked.has(t.ref.name)))
  const at = new Map(boxes.map((b) => [b.name, b]))
  const edges = links.map((l): Edge => {
    const a = at.get(l.from)!, b = at.get(l.to)!, i = a.lines.findIndex((k) => k.name === l.column)
    const y1 = a.y + HEAD + (i < 0 ? 0 : i * ROW) + ROW / 2, y2 = b.y + HEAD / 2
    if (a === b) return { ...l, path: `M${a.x + W},${y1} C${a.x + W + 40},${y1} ${a.x + W + 40},${y2} ${a.x + W},${y2}` }
    const left = b.x < a.x, x1 = left ? a.x : a.x + W, x2 = left ? b.x + W : b.x, bend = b.x === a.x ? 60 : Math.max(40, Math.abs(x2 - x1) / 2), s = left ? -1 : 1
    if (b.x === a.x) return { ...l, path: `M${x1},${y1} C${x1 + bend},${y1} ${x1 + bend},${y2} ${x1},${y2}` }
    return { ...l, path: `M${x1},${y1} C${x1 + s * bend},${y1} ${x2 - s * bend},${y2} ${x2},${y2}` }
  })
  return { boxes, edges, width: Math.max(W, x - GAP_X), height: Math.max(0, height - GAP_Y) }
}

const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!)
const cut = (s: string, n: number) => (s.length > n ? s.slice(0, n - 1) + '…' : s)

export const COLORS = { bg: '#ffffff', fg: '#17202a', muted: '#5d6875', line: '#c9d0d8', head: '#eef1f4', accent: '#2563eb' }

/** A stand-alone picture; every name is escaped. */
export function toSvg(l: Layout, c = COLORS): string {
  const p = 20
  const box = (b: Box) => `<g transform="translate(${b.x},${b.y})"><rect width="${W}" height="${b.h}" rx="4" fill="${c.bg}" stroke="${c.line}"/><path d="M0,${HEAD}H${W}" stroke="${c.line}"/><text x="10" y="17" font-weight="600" fill="${c.fg}">${esc(cut(b.name, 30))}</text>${
    b.lines.map((k, i) => `<text x="10" y="${HEAD + i * ROW + 14}" fill="${c.fg}">${esc(cut(k.name, 20))}</text><text x="${W - 10}" y="${HEAD + i * ROW + 14}" text-anchor="end" fill="${k.mark ? c.accent : c.muted}">${esc(k.mark || cut(k.type, 14))}</text>`).join('')}${
    b.more ? `<text x="10" y="${HEAD + b.lines.length * ROW + 14}" fill="${c.muted}">${b.more} more columns</text>` : ''}</g>`
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${-p} ${-p} ${l.width + 2 * p} ${l.height + 2 * p}" width="${l.width + 2 * p}" height="${l.height + 2 * p}" font-family="Inter, Segoe UI, sans-serif" font-size="12"><rect x="${-p}" y="${-p}" width="100%" height="100%" fill="${c.bg}"/>${
    l.edges.map((e) => `<path d="${e.path}" fill="none" stroke="${c.accent}" stroke-width="1.3"><title>${esc(e.label)}</title></path>`).join('')}${l.boxes.map(box).join('')}</svg>`
}
