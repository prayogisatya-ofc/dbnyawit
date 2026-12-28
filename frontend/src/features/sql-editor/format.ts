import type { Engine } from '../../bindings/api'

const GO = /^[ \t]*GO(?:[ \t]+\d+)?[ \t]*(?:--.*)?$/i

/** The text without meaningless whitespace. Two scripts with the same value do the same thing. */
export function essence(sql: string, engine: Engine): string {
  const ms = engine === 'sqlserver'
  let out = '', i = 0
  const until = (end: string, esc: boolean) => {
    const from = i
    i += 1
    while (i < sql.length) {
      if (esc && sql[i] === '\\') i += 2
      else if (sql[i] === end) { if (sql[i + 1] === end) i += 2; else { i++; break } } else i++
    }
    out += sql.slice(from, i)
  }
  while (i < sql.length) {
    const c = sql[i]!, two = sql.slice(i, i + 2)
    if (c === "'") until("'", !ms)
    else if (c === '"') until('"', !ms)
    else if (c === '`' && !ms) until('`', false)
    else if (c === '[' && ms) until(']', false)
    else if (two === '/*') { const e = sql.indexOf('*/', i + 2), to = e < 0 ? sql.length : e + 2; out += sql.slice(i, to).replace(/\s+/g, ' '); i = to }
    else if ((two === '--' && (ms || /^--(\s|$)/.test(sql.slice(i, i + 3)))) || (c === '#' && !ms)) { let e = sql.indexOf('\n', i); if (e < 0) e = sql.length; out += sql.slice(i, e).trimEnd() + '\n'; i = e }
    else if (/\s/.test(c)) {
      while (i < sql.length && /\s/.test(sql[i]!)) i++
      // Words must stay apart: "a b" is not "ab".
      if (/[\w$@#]$/.test(out) && /[\w$@#]/.test(sql[i] ?? '')) out += ' '
    } else { out += c; i++ }
  }
  return out.trim()
}

/** Formats, and refuses when the result would not be the same SQL. */
export async function formatSql(sql: string, engine: Engine, tabWidth: number): Promise<string> {
  const { format } = await import('sql-formatter')
  const one = (s: string) => {
    if (!s.trim()) return ''
    const r = format(s, { language: engine === 'sqlserver' ? 'transactsql' : engine, tabWidth, keywordCase: 'preserve', linesBetweenQueries: 1 })
    if (essence(r, engine) !== essence(s, engine)) throw new Error('This SQL cannot be formatted without changing it.')
    if (engine === 'sqlserver' && r.split('\n').some((l) => GO.test(l))) throw new Error('This SQL cannot be formatted without creating a new GO line.')
    return r
  }
  if (engine !== 'sqlserver') {
    if (/^\s*delimiter\b/im.test(sql)) throw new Error('Scripts with DELIMITER cannot be formatted. Select a single statement instead.')
    return one(sql)
  }
  const out: string[] = []
  let batch: string[] = []
  for (const l of sql.split('\n')) {
    if (GO.test(l)) { out.push(one(batch.join('\n')), l.trim()); batch = [] } else batch.push(l)
  }
  out.push(one(batch.join('\n')))
  return out.filter(Boolean).join('\n')
}
