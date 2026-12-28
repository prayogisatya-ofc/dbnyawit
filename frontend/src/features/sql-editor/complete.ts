import type { Completion, CompletionContext, CompletionResult } from '@codemirror/autocomplete'
import { api, type DbObject, type Engine } from '../../bindings/api'

export interface Scope { profileId: string; database: string; engine: Engine; live: boolean }

const ID = '(?:`[^`]+`|\\[[^\\]]+\\]|"[^"]+"|[\\w$@#]+)'
const TABLES = new RegExp(`\\b(?:from|join|update|into|table)\\s+(${ID}(?:\\s*\\.\\s*${ID}){0,2})(?:\\s+(?:as\\s+)?(?!(?:where|on|join|inner|left|right|full|cross|set|group|order|having|limit|values|select|union|using|with)\\b)(${ID}))?`, 'gi')
const bare = (s: string) => s.replace(/^[`["]|[`\]"]$/g, '')

export interface Source { parts: string[]; alias: string }
/** Tables named in the text, with their aliases. */
export function sources(sql: string): Source[] {
  const clean = sql.replace(/--.*$|\/\*[\s\S]*?\*\/|'(?:[^']|'')*'/gm, ' ')
  return [...clean.matchAll(TABLES)].map((m) => ({ parts: m[1]!.match(new RegExp(ID, 'g'))!.map(bare), alias: m[2] ? bare(m[2]) : '' }))
}

export function quoteIfNeeded(name: string, engine: Engine): string {
  if (/^[A-Za-z_][\w$]*$/.test(name) && !/^(order|group|user|key|index|table|select|from|where|desc|rank|values|default|check|status|left|right|case|end)$/i.test(name)) return name
  return engine === 'sqlserver' ? `[${name.replace(/]/g, ']]')}]` : `\`${name.replace(/`/g, '``')}\``
}

/** Suggests tables and columns. Everything comes from the metadata cache; failures give no suggestions. */
export function completer(scope: () => Scope) {
  return async (ctx: CompletionContext): Promise<CompletionResult | null> => {
    const s = scope()
    if (!s.live) return null
    const word = ctx.matchBefore(/[\w$@#]*/)!
    if (word.from === word.to && !ctx.explicit && ctx.state.sliceDoc(word.from - 1, word.from) !== '.') return null
    const ms = s.engine === 'sqlserver'
    const around = ctx.state.sliceDoc(Math.max(0, ctx.pos - 8000), Math.min(ctx.state.doc.length, ctx.pos + 8000))
    const used = sources(around)
    const objects = async (db: string, schema: string) => {
      const lists = await Promise.all((['table', 'view'] as const).map((k) => api.objects(s.profileId, db, schema, k, false).then((l) => l.items, (): DbObject[] => [])))
      return lists.flat().map((o): Completion => ({ label: o.name, type: o.kind === 'table' ? 'class' : 'interface', detail: o.kind, apply: quoteIfNeeded(o.name, s.engine), boost: 1 }))
    }
    const columns = async (x: Source) => {
      const name = x.parts[x.parts.length - 1]!, owner = x.parts[x.parts.length - 2]
      const ref = ms ? { database: x.parts.length === 3 ? x.parts[0]! : s.database, schema: owner ?? 'dbo', name, kind: 'table' as const } : { database: owner ?? s.database, schema: '', name, kind: 'table' as const }
      const st = await api.structure(s.profileId, ref, false).catch(() => null)
      return st?.columns.map((c): Completion => ({ label: c.name, type: 'property', detail: c.type, apply: quoteIfNeeded(c.name, s.engine), boost: 2 })) ?? []
    }
    const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
    const before = new RegExp(`(${ID})\\s*\\.\\s*$`).exec(ctx.state.sliceDoc(Math.max(0, word.from - 200), word.from))
    let options: Completion[]
    if (before) {
      const q = bare(before[1]!)
      const hit = used.find((x) => same(x.alias, q)) ?? used.find((x) => same(x.parts[x.parts.length - 1]!, q))
      options = hit ? await columns(hit) : await objects(ms ? s.database : q, ms ? q : '')
    } else {
      const cols = (await Promise.all(used.slice(0, 8).map(columns))).flat()
      const seen = new Set<string>()
      options = [...cols.filter((c) => !seen.has(c.label) && seen.add(c.label)), ...await objects(s.database, ms ? 'dbo' : '')]
    }
    if (ctx.aborted || !options.length) return null
    return { from: word.from, options, validFor: /^[\w$@#]*$/ }
  }
}
