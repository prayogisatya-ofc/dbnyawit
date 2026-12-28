import { ChevronLeft, ChevronRight, Filter as FilterIcon, MoreHorizontal, Plus, RefreshCw, Square, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState, type MouseEvent, type ReactNode } from 'react'
import { api, type Column, type DesignKind, type Filter, type FilterOp, type Structure } from '../../bindings/api'
import { browse, cancelTable, copy, countRows, importInto, newSql, unlockWrites } from '../../app/actions'
import { connected, errorText, isBusy, isFinal, patchTab, set, useApp, type Design, type TableTab } from '../../stores/app'
import { showMenu, type MenuEntry } from '../../components/Menu'
import { ask, CANCEL, showError, toast } from '../../stores/ui'
import { ExportDialog } from '../results/ExportDialog'
import { Grid, type GridEdit } from '../results/Grid'
import { count, none, removeRows, revert, setCell, toChanges } from './edits'
import { Elapsed } from '../sql-editor/SqlTabView'

const OPS: [FilterOp, string][] = [['eq', 'equals'], ['ne', 'not equal'], ['contains', 'contains'], ['lt', '<'], ['le', '≤'], ['gt', '>'], ['ge', '≥'], ['between', 'between'], ['null', 'is NULL'], ['notnull', 'is not NULL']]
const opsFor = (c?: Column) => OPS.filter(([o]) => o !== 'contains' || c?.kind !== 'binary')

function Filters({ tab, columns, onClose }: { tab: TableTab; columns: Column[]; onClose: () => void }) {
  const [list, setList] = useState<Filter[]>(() => (tab.request.filters.length ? tab.request.filters : [{ column: columns[0]?.name ?? '', op: 'eq', value: '', value2: '' }]))
  const edit = (i: number, p: Partial<Filter>) => setList(list.map((f, k) => (k === i ? { ...f, ...p } : f)))
  return (
    <form className="flex flex-col gap-1.5 p-2 border-b border-line bg-bg shrink-0" onSubmit={(e) => { e.preventDefault(); browse(tab.id, { filters: list, page: 0 }) }}>
      {list.map((f, i) => (
        <div key={i} className="flex items-center gap-1.5">
          <span className="w-10 text-right text-muted">{i ? 'and' : 'where'}</span>
          <select className="field w-48" aria-label="Column" value={f.column} onChange={(e) => edit(i, { column: e.target.value })}>{columns.map((c) => <option key={c.name}>{c.name}</option>)}</select>
          <select className="field w-28" aria-label="Condition" value={f.op} onChange={(e) => edit(i, { op: e.target.value as FilterOp })}>{opsFor(columns.find((c) => c.name === f.column)).map(([o, l]) => <option key={o} value={o}>{l}</option>)}</select>
          {f.op !== 'null' && f.op !== 'notnull' && <input className="field w-56 font-mono" aria-label="Value" placeholder={columns.find((c) => c.name === f.column)?.type} value={f.value} onChange={(e) => edit(i, { value: e.target.value })} />}
          {f.op === 'between' && <><span className="text-muted">and</span><input className="field w-56 font-mono" aria-label="Second value" value={f.value2} onChange={(e) => edit(i, { value2: e.target.value })} /></>}
          <button type="button" className="tool px-1.5" aria-label="Remove condition" onClick={() => setList(list.filter((_, k) => k !== i))}><X size={14} /></button>
        </div>
      ))}
      <div className="flex gap-1.5 pl-11">
        <button type="button" className="tool" onClick={() => setList([...list, { column: columns[0]?.name ?? '', op: 'eq', value: '', value2: '' }])}><Plus size={14} />Add condition</button>
        <button className="btn btn-primary">Apply</button>
        <button type="button" className="btn" onClick={() => { browse(tab.id, { filters: [], page: 0 }); onClose() }}>Clear filter</button>
      </div>
    </form>
  )
}

function Data({ tab, structure, active }: { tab: TableTab; structure: Structure | null; active: boolean }) {
  const [filtering, setFiltering] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [rows, setRows] = useState<number[] | null>(null)
  const [counted, setCounted] = useState({ id: '', text: '' })
  const { job, request, count: counting } = tab
  const [edits, setEdits] = useState(none)
  const [applying, setApplying] = useState(false)
  const jobId = job?.id, tabId = tab.id
  useEffect(() => { setEdits(none()) }, [jobId])
  const pending = count(edits)
  useEffect(() => { patchTab(tabId, { pending }) }, [tabId, pending])
  const countId = counting?.state === 'completed' ? counting.id : ''
  useEffect(() => { if (countId) api.readCell(countId, 0, 0, 0).then((c) => setCounted({ id: countId, text: c.text }), () => {}) }, [countId])
  const total = countId !== '' && counted.id === countId ? counted.text : null
  const r = job?.results[0]
  const shown = isFinal(job) ? job : null
  const more = !!r?.truncated
  const start = request.page * request.size
  const base = r?.rowCount ?? 0
  // The grid shows the table's own columns in order, so positions match.
  const editable = !!structure && tab.ref.kind === 'table' && structure.key.length > 0 && !!r && r.columns.length === structure.columns.length && r.columns.every((c, i) => c.name === structure.columns[i]!.name)
  const canAdd = editable || (!!structure && tab.ref.kind === 'table' && !!r && r.columns.length === structure.columns.length)
  const edit = useMemo((): GridEdit | undefined => canAdd && structure ? {
    added: edits.added.length,
    value: (row, col, loaded) => {
      if (row >= base) { const v = edits.added[row - base]?.get(col); return v === undefined ? { p: structure.columns[col]!.default !== null || structure.columns[col]!.locked ? '(default)' : '', n: 0 } : v }
      const v = edits.changed.get(row)?.set.get(col)
      return v === undefined ? loaded : v
    },
    state: (row) => (row >= base ? 'added' : edits.deleted.has(row) ? 'deleted' : edits.changed.has(row) ? 'changed' : ''),
    locked: (col) => structure.columns[col]!.locked,
    set: (row, col, text, loaded) => { if (row >= base || editable) setEdits((e) => setCell(e, base, row, col, text, loaded)); else toast('info', 'Rows of a table without a unique key cannot be changed here.') },
    remove: (rows, loaded) => { if (editable) setEdits((e) => removeRows(e, base, rows, loaded)); else toast('info', 'Rows of a table without a unique key cannot be deleted here.') },
    duplicate: (row, loaded) => void (async () => {
      const m = new Map<number, string | null>()
      for (let c = 0; c < structure.columns.length; c++) {
        if (structure.columns[c]!.locked) continue
        const own = row >= base ? edits.added[row - base]?.get(c) : edits.changed.get(row)?.set.get(c)
        let v = own === undefined ? loaded?.[c] : own
        if (v !== null && typeof v === 'object' && jobId) {
          const full = await api.readCell(jobId, 0, row, c)
          if (!full.complete) return toast('warning', `${structure.columns[c]!.name} is too large to duplicate.`)
          v = full.text
        }
        if (v !== undefined) m.set(c, v as string | null)
      }
      setEdits((e) => ({ ...e, added: [...e.added, m] }))
    })().catch(showError),
    revert: (rows) => setEdits((e) => revert(e, base, rows)),
  } : undefined, [canAdd, editable, structure, edits, base, jobId])

  const apply = async () => {
    if (!structure) return
    const req = { ref: tab.ref, changes: toChanges(edits, structure) }
    setApplying(true)
    try {
      const p = await api.reviewChanges(tab.profileId, req)
      const prod = useApp.getState().profiles.find((x) => x.id === tab.profileId)?.environment === 'production'
      const a = await ask({
        title: `Save ${pending} ${pending === 1 ? 'change' : 'changes'}?`, severity: prod ? 'danger' : p.warnings.length ? 'warning' : undefined, body: `Target: ${p.target}`,
        list: p.warnings.length ? p.warnings : undefined, detail: p.sql.join(';\n') + ';', choices: [CANCEL, { id: 'go', label: 'Save to database', kind: prod ? 'danger' : 'primary' }],
      })
      if (a.id !== 'go') return
      const n = await api.applyChanges(tab.profileId, req, p.token)
      toast('info', `${n} ${n === 1 ? 'change' : 'changes'} saved.`)
      setEdits(none())
      patchTab(tabId, { pending: 0, count: null })
      browse(tabId)
    } catch (e) {
      const x = e as { code?: string }
      if (x.code === 'read-only') { if (await unlockWrites(tab.profileId)) toast('info', 'Writes are unlocked for 15 minutes. Save again.') } else showError(e)
    } finally {
      setApplying(false)
    }
  }
  const sort = (column: string, add: boolean) => {
    const cur = request.sorts.find((s) => s.column === column)
    const next = !cur ? [{ column, desc: false }] : cur.desc ? [] : [{ column, desc: true }]
    browse(tab.id, { sorts: add ? [...request.sorts.filter((s) => s.column !== column), ...next] : next, page: 0 })
  }
  return (
    <>
      <div className="flex items-center gap-1 px-2 h-10 border-b border-line shrink-0">
        <button className="tool" title="Refresh (F5)" disabled={isBusy(job)} onClick={() => browse(tab.id)}><RefreshCw size={14} />Refresh</button>
        <button className="tool" aria-pressed={filtering} disabled={!structure} onClick={() => setFiltering(!filtering)}><FilterIcon size={14} />Filter{request.filters.length > 0 && ` (${request.filters.length})`}</button>
        <button className="tool" disabled={!shown || !r?.rowCount} onClick={() => setExporting(true)}>Export…</button>{tab.ref.kind === 'table' && <button className="tool" onClick={() => importInto(tab.profileId, tab.ref)}>Import…</button>}
        {canAdd && <button className="tool" disabled={!shown} onClick={() => setEdits((e) => ({ ...e, added: [...e.added, new Map()] }))}><Plus size={14} />Add row</button>}
        {pending > 0 && <><button className="btn btn-primary" disabled={applying} onClick={() => void apply()}>Review and save ({pending})…</button><button className="btn" disabled={applying} onClick={() => setEdits(none())}>Discard</button></>}
        {isBusy(job) && <button className="tool" onClick={() => cancelTable(tab.id)}><Square size={12} />Stop</button>}
        <span className="flex-1" />
        {structure && tab.ref.kind === 'table' && !structure.key.length && <span className="badge border-line text-muted" title="Without a primary key or unique key, single rows cannot be identified safely.">Rows are read-only</span>}
        {tab.unstable && <span className="text-warn px-2" title="Rows may repeat or go missing between pages when the data changes.">No unique key: page order is not guaranteed</span>}
        <button className="tool px-1.5" aria-label="Previous page" disabled={request.page === 0 || isBusy(job)} onClick={() => browse(tab.id, { page: request.page - 1 })}><ChevronLeft size={16} /></button>
        <span className="tabular-nums whitespace-nowrap">{r && shown ? (r.rowCount ? `${(start + 1).toLocaleString()}–${(start + r.rowCount).toLocaleString()}` : '0') : '…'}{total !== null && ` of ${BigInt(total).toLocaleString()}`}</span>
        <button className="tool px-1.5" aria-label="Next page" disabled={!more || isBusy(job)} onClick={() => browse(tab.id, { page: request.page + 1 })}><ChevronRight size={16} /></button>
        {total === null && <button className="tool" disabled={isBusy(counting)} title="Runs COUNT(*), which can be slow on large tables" onClick={() => countRows(tab.id)}>{isBusy(counting) ? 'Counting…' : 'Count rows'}</button>}
      </div>
      {filtering && structure && <Filters key={JSON.stringify(request.filters)} tab={tab} columns={structure.columns} onClose={() => setFiltering(false)} />}
      <div className="flex-1 min-h-0 relative">
        {active && shown?.error && <div className="p-4"><p className="text-danger whitespace-pre-line select-text">{errorText(shown.error)}</p><button className="btn mt-3" onClick={() => browse(tab.id)}>Try again</button></div>}
        {active && r && shown && !shown.error && (r.rowCount + edits.added.length > 0
          ? <Grid key={job!.id} jobId={job!.id} result={0} columns={r.columns} rowCount={r.rowCount} firstRow={start} sorts={request.sorts} onSort={sort} onSelection={setRows} edit={edit} layout={tab.id} source={{ profileId: tab.profileId, ref: tab.ref }} />
          : <p className="p-4 text-muted">{request.filters.length ? 'No rows match the filter.' : request.page ? 'There are no more rows.' : 'This table is empty.'}</p>)}
        {isBusy(job) && <p className="p-4 text-muted">Loading… <Elapsed job={job!} /></p>}
      </div>
      {exporting && r && <ExportDialog onClose={() => setExporting(false)} scopes={[
        { id: 'table', table: tab.ref.kind === 'table', label: request.filters.length ? 'Every row that matches the filter, read from the server' : 'The whole table, read from the server', start: (o) => api.exportTable(tab.profileId, request, o) },
        { id: 'page', label: `This page (${r.rowCount.toLocaleString()} rows)`, start: (csv) => api.exportResult({ jobId: job!.id, result: 0, rows: null, name: tab.title, csv }) },
        ...(rows ? [{ id: 'sel', label: `${rows.length.toLocaleString()} selected rows`, start: (csv: Parameters<typeof api.exportTable>[2]) => api.exportResult({ jobId: job!.id, result: 0, rows, name: tab.title, csv }) }] : []),
      ]} />}
    </>
  )
}

function Table({ head, rows, label }: { head: string[]; rows: ReactNode[][]; label: string }) {
  if (!rows.length) return <p className="text-muted">None</p>
  return (
    <table className="border-collapse select-text" aria-label={label}>
      <thead><tr>{head.map((h) => <th key={h} aria-label={h || 'Actions'} className="text-left font-semibold px-2.5 py-1 border border-line bg-bg whitespace-nowrap">{h}</th>)}</tr></thead>
      <tbody>{rows.map((r, i) => <tr key={i}>{r.map((c, k) => <td key={k} className="px-2.5 py-1 border border-line align-top font-mono text-xs">{c}</td>)}</tr>)}</tbody>
    </table>
  )
}

function StructureView({ s, profileId }: { s: Structure; profileId: string }) {
  const key = new Set(s.indexes.find((i) => i.primary)?.columns)
  const table = s.ref.kind === 'table'
  const open = (kind: DesignKind, x: Partial<Design> = {}) => set({ designing: { profileId, ref: s.ref, kind, columns: s.columns, ...x } })
  const menu = (items: MenuEntry[]) => (e: MouseEvent) => { const b = e.currentTarget.getBoundingClientRect(); showMenu(b.left, b.bottom + 2, items) }
  const columnMenu = (c: Column) => menu([
    { label: 'Change type, NULL or default…', disabled: c.computed, why: 'Generated columns are changed with SQL', run: () => open('change-column', { column: c }) },
    { label: 'Rename column…', run: () => open('rename-column', { name: c.name }) }, null, { label: 'Drop column…', danger: true, run: () => open('drop-column', { name: c.name }) }])
  const more = (label: string, on: (e: MouseEvent) => void) => <button className="tool h-5 px-1" aria-label={label} onClick={on}><MoreHorizontal size={14} /></button>
  const title = (t: string, ...adds: [string, DesignKind][]) => (
    <div className="flex items-center gap-2 mb-2"><h3 className="font-semibold">{t}</h3>{table && adds.map(([l, k]) => <button key={k} className="tool" onClick={() => open(k)}><Plus size={14} />{l}</button>)}</div>
  )
  return (
    <div className="flex-1 overflow-auto p-4 flex flex-col gap-5">
      <section>{title('Columns', ['Add column', 'add-column'])}
        <Table label="Columns" head={['#', 'Name', 'Type', 'NULL', 'Default', 'Key', 'Extra', 'Comment', '']} rows={s.columns.map((c) => [String(c.ordinal), c.name, c.type, c.nullable ? 'yes' : 'no', c.default, key.has(c.name) ? 'PRIMARY' : '', [c.identity && 'auto number', c.computed && 'generated'].filter(Boolean).join(', '), c.comment, table && more(`Change ${c.name}`, columnMenu(c))])} /></section>
      <section>{key.size ? title('Keys and indexes', ['Add index', 'add-index']) : title('Keys and indexes', ['Add index', 'add-index'], ['Add primary key', 'add-primary-key'])}
        <Table label="Indexes" head={['Name', 'Kind', 'Columns', 'Included', 'Type', '']} rows={s.indexes.map((i) => [i.name, i.primary ? 'primary key' : i.unique ? 'unique' : 'index', i.columns.join(', ') + (i.partial ? ' (partial)' : ''), i.included.join(', '), i.type.toLowerCase(), table && more(`Change ${i.name}`, menu([{ label: i.primary ? 'Drop primary key…' : 'Drop index…', danger: true, run: () => open('drop-index', { name: i.name }) }]))])} /></section>
      <section>{title('Foreign keys', ['Add foreign key', 'add-foreign-key'])}
        <Table label="Foreign keys" head={['Name', 'Columns', 'References', 'On update', 'On delete', '']} rows={s.foreignKeys.map((f) => [f.name, f.columns.join(', '), `${f.refSchema}.${f.refTable} (${f.refColumns.join(', ')})`, f.onUpdate, f.onDelete, table && more(`Change ${f.name}`, menu([{ label: 'Drop foreign key…', danger: true, run: () => open('drop-foreign-key', { name: f.name }) }]))])} />
      </section>
      <section>{title('Check constraints', ['Add check', 'add-check'])}
        <Table label="Check constraints" head={['Name', 'Condition', 'State']} rows={s.checks.map((c) => [c.name, c.detail, c.disabled ? 'disabled' : 'enforced'])} /></section>
      <section>{title('Triggers')}
        <Table label="Triggers" head={['Name', 'Runs', 'State']} rows={s.triggers.map((x) => [x.name, x.detail, x.disabled ? 'disabled' : 'enabled'])} /></section>
    </div>
  )
}

function Ddl({ tab }: { tab: TableTab }) {
  const version = useApp((s) => s.metadataVersion[tab.profileId])
  const [d, setD] = useState<{ ddl: string; note: string; error?: string } | null>(null)
  const { profileId, ref } = tab
  useEffect(() => { let on = true; api.definition(profileId, ref).then((x) => on && setD(x), (e) => on && setD({ ddl: '', note: '', error: errorText(e) })); return () => { on = false } }, [profileId, ref, version])
  if (!d) return <p className="p-4 text-muted">Loading…</p>
  if (d.error) return <p className="p-4 text-danger whitespace-pre-line select-text">{d.error}</p>
  return (
    <div className="flex flex-col flex-1 min-h-0">
      <div className="flex items-center gap-1 px-2 h-10 border-b border-line shrink-0">
        <button className="tool" onClick={() => copy(d.ddl, 'Definition')}>Copy</button>
        <button className="tool" onClick={() => newSql({ text: d.ddl, profileId, database: ref.database })}>Open in editor</button>
        {d.note && <span className="text-muted px-2 truncate" title={d.note}>{d.note}</span>}
      </div>
      <pre className="flex-1 overflow-auto p-4 font-mono text-xs bg-panel select-text">{d.ddl}</pre>
    </div>
  )
}

export function TableTabView({ tab, active }: { tab: TableTab; active: boolean }) {
  const live = useApp((s) => connected(s, tab.profileId))
  const version = useApp((s) => s.metadataVersion[tab.profileId] ?? 0)
  const [s, setS] = useState<Structure | null>(null)
  const [error, setError] = useState('')
  const { profileId, ref, id } = tab
  const browsable = ref.kind === 'table' || ref.kind === 'view'
  const load = useCallback(async (refresh: boolean) => {
    if (!browsable) return
    try { setS(await api.structure(profileId, ref, refresh)); setError('') } catch (e) { setError(errorText(e as never)) }
  }, [browsable, profileId, ref])
  useEffect(() => { if (live) void load(version > 0) }, [live, load, version])
  const wantsData = tab.view === 'data' && !tab.job && browsable
  useEffect(() => { if (wantsData && live) browse(id) }, [wantsData, live, id])
  const views = browsable ? (['data', 'structure', 'ddl'] as const) : (['ddl'] as const)
  const view = browsable ? tab.view : 'ddl'
  return (
    <div className={active ? 'flex flex-col h-full min-h-0' : 'hidden'} role="tabpanel" aria-label={tab.title}>
      <div className="flex items-center border-b border-line shrink-0 bg-bg" role="tablist" aria-label="Table views">
        {views.map((v) => <button key={v} role="tab" aria-selected={view === v} className="subtab" onClick={() => patchTab(id, { view: v })}>{{ data: 'Data', structure: 'Structure', ddl: 'DDL' }[v]}</button>)}
        <span className="flex-1" /><span className="text-muted px-3 truncate select-text">{[ref.database, ref.schema, ref.name].filter(Boolean).join('.')}</span>
      </div>
      {browsable && (tab.job || view === 'data') && <div className={live && view === 'data' ? 'contents' : 'hidden'}><Data tab={tab} structure={s} active={active && live && view === 'data'} /></div>}
      {!live ? <div className="p-4"><p className="mb-3 text-muted">This connection is closed.</p><button className="btn" onClick={() => browse(id)}>Connect and reload</button></div>
        : view === 'data' ? null
        : view === 'ddl' ? (active && <Ddl tab={tab} />)
        : s ? <StructureView s={s} profileId={profileId} /> : <p className={`p-4 whitespace-pre-line ${error ? 'text-danger select-text' : 'text-muted'}`}>{error || 'Loading…'}</p>}
    </div>
  )
}
