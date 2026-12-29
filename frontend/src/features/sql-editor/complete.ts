import { snippetCompletion, type Completion, type CompletionContext, type CompletionResult } from '@codemirror/autocomplete'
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

const snip = (label: string, detail: string, text: string) => snippetCompletion(text, { label, detail, type: 'text', boost: -1 })
const COMMON = [
  snip('sel', 'SELECT … WHERE', 'SELECT ${columns}\nFROM ${table}\nWHERE ${condition};'),
  snip('selj', 'SELECT … JOIN', 'SELECT ${columns}\nFROM ${table} a\nJOIN ${other} b ON b.${key} = a.${key};'),
  snip('grp', 'SELECT … GROUP BY', 'SELECT ${column}, COUNT(*) AS total\nFROM ${table}\nGROUP BY ${column}\nORDER BY total DESC;'),
  snip('ins', 'INSERT', 'INSERT INTO ${table} (${columns})\nVALUES (${values});'),
  snip('upd', 'UPDATE', 'UPDATE ${table}\nSET ${column} = ${value}\nWHERE ${condition};'),
  snip('del', 'DELETE', 'DELETE FROM ${table}\nWHERE ${condition};'),
  snip('cse', 'CASE', 'CASE WHEN ${condition} THEN ${value} ELSE ${other} END'),
  snip('cte', 'WITH … SELECT', 'WITH ${name} AS (\n    ${query}\n)\nSELECT *\nFROM ${name};'),
]
export const SNIPPETS: Record<'mysql' | 'tsql', Completion[]> = {
  mysql: [...COMMON, snip('proc', 'procedure', 'DELIMITER $$\nCREATE PROCEDURE ${name}()\nBEGIN\n    ${body}\nEND$$\nDELIMITER ;')],
  tsql: [...COMMON, snip('proc', 'procedure', 'CREATE PROCEDURE ${name}\nAS\nBEGIN\n    SET NOCOUNT ON;\n    ${body}\nEND\nGO'), snip('tryc', 'TRY … CATCH', 'BEGIN TRY\n    ${body}\nEND TRY\nBEGIN CATCH\n    THROW;\nEND CATCH;')],
}

/** Suggests snippets, tables and columns. Everything comes from the metadata cache; failures give no suggestions. */
export function completer(scope: () => Scope) {
  return async (ctx: CompletionContext): Promise<CompletionResult | null> => {
    const s = scope()
    const word = ctx.matchBefore(/[\w$@#]*/)!
    const snippets = SNIPPETS[s.engine === 'sqlserver' ? 'tsql' : 'mysql']
    if (!s.live) return word.from === word.to && !ctx.explicit ? null : { from: word.from, options: snippets, validFor: /^[\w$@#]*$/ }
    const ms = s.engine === 'sqlserver'
    const joining = /\bjoin\s+$/i.test(ctx.state.sliceDoc(Math.max(0, word.from - 40), word.from))
    if (word.from === word.to && !ctx.explicit && !joining && ctx.state.sliceDoc(word.from - 1, word.from) !== '.') return null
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
    if (joining) {
      // Foreign keys give the whole rest of the line: table, alias and ON.
      const named = used.filter((x) => ms ? x.parts.length < 3 || same(x.parts[0]!, s.database) : x.parts.length === 1 || same(x.parts[0]!, s.database))
        .map((x) => ({ schema: ms ? x.parts[x.parts.length - 2] ?? '' : '', name: x.parts[x.parts.length - 1]!, alias: x.alias }))
      const joins = named.length ? await api.joinOptions(s.profileId, s.database, named).catch(() => []) : []
      options = [...joins.map((j): Completion => ({ label: j.label, apply: j.text, detail: j.detail, type: 'keyword', boost: 50 })), ...await objects(s.database, ms ? 'dbo' : '')]
    } else if (before) {
      const q = bare(before[1]!)
      const hit = used.find((x) => same(x.alias, q)) ?? used.find((x) => same(x.parts[x.parts.length - 1]!, q))
      options = hit ? await columns(hit) : await objects(ms ? s.database : q, ms ? q : '')
    } else {
      const cols = (await Promise.all(used.slice(0, 8).map(columns))).flat()
      const seen = new Set<string>()
      options = [...cols.filter((c) => !seen.has(c.label) && seen.add(c.label)), ...await objects(s.database, ms ? 'dbo' : ''), ...snippets]
    }
    if (ctx.aborted || !options.length) return null
    return { from: word.from, options, validFor: /^[\w$@#]*$/ }
  }
}
