import { decimal } from '../../app/words'
import type { Cell } from '../../bindings/api'

export interface Range { r0: number; c0: number; r1: number; c1: number }
export const rangeOf = (s: Range) => ({ top: Math.min(s.r0, s.r1), bottom: Math.max(s.r0, s.r1), left: Math.min(s.c0, s.c1), right: Math.max(s.c0, s.c1) })
export function inRange(s: Range, r: number, c: number) {
  const x = rangeOf(s)
  return r >= x.top && r <= x.bottom && c >= x.left && c <= x.right
}

/** One line for the grid. NULL and the empty string look different. */
export function cellText(v: Cell): string {
  if (v === null) return 'NULL'
  if (typeof v === 'object' && v.n === 0) return v.p // a placeholder, not a value
  const s = typeof v === 'object' ? v.p + '…' : v
  return s.length > 500 ? s.slice(0, 500).replace(/[\r\n]+/g, ' ↵ ') + '…' : s.replace(/\r\n|\r|\n/g, ' ↵ ')
}

/** Tab-separated text that spreadsheets and editors accept. NULL becomes the word NULL. */
export function tsv(rows: (string | null)[][], header: string[] | null): string {
  const single = rows.length === 1 && rows[0]!.length === 1 && !header
  if (single) return rows[0]![0] ?? 'NULL'
  const f = (v: string | null) => (v === null ? 'NULL' : /[\t\r\n"]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v)
  return [...(header ? [header] : []), ...rows].map((r) => r.map(f).join('\t')).join('\n')
}

export function prettyJson(text: string): string | null {
  // Reformat without JSON.parse of numbers: 9007199254740993 must not change.
  try {
    JSON.parse(text)
  } catch {
    return null
  }
  let out = '', depth = 0, str = false
  const nl = () => '\n' + '  '.repeat(depth)
  for (let i = 0; i < text.length; i++) {
    const c = text[i]!
    if (str) {
      out += c
      if (c === '\\') out += text[++i] ?? ''
      else if (c === '"') str = false
    } else if (c === '"') { str = true; out += c }
    else if (c === '{' || c === '[') {
      const rest = text.slice(i + 1).match(/^\s*([}\]])/)
      if (rest) { out += c + rest[1]; i += rest[0].length } else { depth++; out += c + nl() }
    } else if (c === '}' || c === ']') { depth--; out += nl() + c }
    else if (c === ',') out += c + nl()
    else if (c === ':') out += ': '
    else if (!/\s/.test(c)) out += c
  }
  return out
}

export const bytes = (n: number) => (n < 1024 ? `${n} byte` : n < 1 << 20 ? `${decimal(n / 1024, 1)} KiB` : `${decimal(n / (1 << 20), 1)} MiB`)
export const duration = (ms: number) => (ms < 1000 ? `${ms < 10 ? decimal(ms, 1) : Math.round(ms)} ms` : ms < 60000 ? `${decimal(ms / 1000, 2)} dtk` : `${Math.floor(ms / 60000)} mnt ${Math.round((ms % 60000) / 1000)} dtk`)
export const rowsText = (n: number) => `${n.toLocaleString('id-ID')} baris`
