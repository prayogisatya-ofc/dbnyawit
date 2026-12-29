import { ChevronLeft, ChevronRight, Filter as FilterIcon, KeyRound, MoreHorizontal, Plus, RefreshCw, Square, Undo2, X } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState, type MouseEvent, type ReactNode } from 'react'
import { api, type Column, type DesignKind, type Filter, type FilterOp, type Structure } from '../../bindings/api'
import { browse, cancelTable, copy, countRows, importInto, newSql, undoSave, unlockWrites } from '../../app/actions'
import { connected, errorText, isBusy, isFinal, patchTab, set, tableKey, useApp, type Design, type TableTab } from '../../stores/app'
import { Plain } from '../../components/Plain'
import { showMenu, type MenuEntry } from '../../components/Menu'
import { ask, CANCEL, showError, toast } from '../../stores/ui'
import { ExportDialog } from '../results/ExportDialog'
import { Grid, type GridEdit } from '../results/Grid'
import { count, none, removeRows, revert, setCell, toChanges } from './edits'
import { KeyDialog } from './KeyDialog'
import { opsFor } from './ops'
import { Elapsed } from '../sql-editor/SqlTabView'

function Filters({ tab, columns, onClose }: { tab: TableTab; columns: Column[]; onClose: () => void }) {
  const [list, setList] = useState<Filter[]>(() => (tab.request.filters.length ? tab.request.filters : [{ column: columns[0]?.name ?? '', op: 'eq', value: '', value2: '' }]))
  const edit = (i: number, p: Partial<Filter>) => setList(list.map((f, k) => (k === i ? { ...f, ...p } : f)))
  return (
    <form className="flex flex-col gap-1.5 p-2 border-b border-line bg-bg shrink-0" onSubmit={(e) => { e.preventDefault(); browse(tab.id, { filters: list, page: 0 }) }}>
      {list.map((f, i) => (
        <div key={i} className="flex items-center gap-1.5">
          <span className="w-10 text-right text-muted">{i ? 'dan' : 'jika'}</span>
          <select className="field w-48" aria-label="Kolom" value={f.column} onChange={(e) => edit(i, { column: e.target.value })}>{columns.map((c) => <option key={c.name}>{c.name}</option>)}</select>
          <select className="field w-28" aria-label="Kondisi" value={f.op} onChange={(e) => edit(i, { op: e.target.value as FilterOp })}>{opsFor(columns.find((c) => c.name === f.column)).map(([o, l]) => <option key={o} value={o}>{l}</option>)}</select>
          {f.op !== 'null' && f.op !== 'notnull' && <input className="field w-56 font-mono" aria-label="Nilai" placeholder={columns.find((c) => c.name === f.column)?.type} value={f.value} onChange={(e) => edit(i, { value: e.target.value })} />}
          {f.op === 'between' && <><span className="text-muted">dan</span><input className="field w-56 font-mono" aria-label="Nilai kedua" value={f.value2} onChange={(e) => edit(i, { value2: e.target.value })} /></>}
          <button type="button" className="tool px-1.5" aria-label="Buang kondisi" onClick={() => setList(list.filter((_, k) => k !== i))}><X size={14} /></button>
        </div>
      ))}
      <div className="flex gap-1.5 pl-11">
        <button type="button" className="tool" onClick={() => setList([...list, { column: columns[0]?.name ?? '', op: 'eq', value: '', value2: '' }])}><Plus size={14} />Tambah kondisi</button>
        <button className="btn btn-primary">Terapkan</button>
        <button type="button" className="btn" onClick={() => { browse(tab.id, { filters: [], page: 0 }); onClose() }}>Hapus saringan</button>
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
  // Changes made while saving, or on rows that are about to be read again, would be lost.
  const [savedJob, setSavedJob] = useState('')
  const frozen = applying || (!!jobId && savedJob === jobId)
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
  const canEdit = !!structure && tab.ref.kind === 'table' && !!r && r.columns.length === structure.columns.length && r.columns.every((c, i) => c.name === structure.columns[i]!.name)
  // Without a key of its own, the table needs columns chosen by the user.
  const ownKey = !!structure?.key.length
  const keyId = tableKey(tab.profileId, tab.ref)
  const saved = useApp((s) => s.rowKeys[keyId])
  const chosen = useMemo(() => (!ownKey && saved?.every((n) => structure?.columns.some((c) => c.name === n && c.matchable)) ? saved : []), [ownKey, saved, structure])
  const editable = canEdit && (ownKey || chosen.length > 0)
  const [choosing, setChoosing] = useState<{ then: (() => void)[]; problem?: string } | null>(null)
  const edit = useMemo((): GridEdit | undefined => {
    if (!canEdit || !structure) return undefined
    const free = () => { if (frozen) toast('info', 'Perubahan sebelumnya masih disimpan. Tunggu sebentar.'); return !frozen }
    const ready = (row: number, then: () => void) => {
      if (!free()) return false
      if (row >= base || editable) return true
      setChoosing((c) => ({ then: [...(c?.then ?? []), then] }))
      return false
    }
    return {
    ready,
    added: edits.added.length,
    value: (row, col, loaded) => {
      if (row >= base) { const v = edits.added[row - base]?.get(col); return v === undefined ? { p: structure.columns[col]!.default !== null || structure.columns[col]!.locked ? '(default)' : '', n: 0 } : v }
      const v = edits.changed.get(row)?.set.get(col)
      return v === undefined ? loaded : v
    },
    state: (row) => (row >= base ? 'added' : edits.deleted.has(row) ? 'deleted' : edits.changed.has(row) ? 'changed' : ''),
    locked: (col) => structure.columns[col]!.locked,
    set: (row, col, text, loaded) => { const run = () => setEdits((e) => setCell(e, base, row, col, text, loaded)); if (ready(row, run)) run() },
    remove: (rows, loaded) => { const run = () => setEdits((e) => removeRows(e, base, rows, loaded)); if (ready(Math.min(...rows), run)) run() },
    duplicate: (row, loaded) => void (async () => {
      if (!free()) return
      const m = new Map<number, string | null>()
      for (let c = 0; c < structure.columns.length; c++) {
        if (structure.columns[c]!.locked) continue
        const own = row >= base ? edits.added[row - base]?.get(c) : edits.changed.get(row)?.set.get(c)
        let v = own === undefined ? loaded?.[c] : own
        if (v !== null && typeof v === 'object' && jobId) {
          const full = await api.readCell(jobId, 0, row, c)
          if (!full.complete) return toast('warning', `${structure.columns[c]!.name} terlalu besar buat digandakan.`)
          v = full.text
        }
        if (v !== undefined) m.set(c, v as string | null)
      }
      setEdits((e) => ({ ...e, added: [...e.added, m] }))
    })().catch(showError),
    revert: (rows) => { if (free()) setEdits((e) => revert(e, base, rows)) },
    }
  }, [canEdit, editable, frozen, structure, edits, base, jobId])

  const apply = async () => {
    if (!structure) return
    const req = { ref: tab.ref, changes: toChanges(edits, structure), key: chosen }
    setApplying(true)
    try {
      const p = await api.reviewChanges(tab.profileId, req)
      const prod = useApp.getState().profiles.find((x) => x.id === tab.profileId)?.environment === 'production'
      const a = await ask({
        title: `Simpan ${pending} perubahan?`, severity: prod ? 'danger' : p.warnings.length ? 'warning' : undefined, body: `Tujuan: ${p.target}`,
        list: p.warnings.length ? p.warnings : undefined, detail: p.sql.join(';\n') + ';', choices: [CANCEL, { id: 'go', label: 'Simpan ke database', kind: prod ? 'danger' : 'primary' }],
      })
      if (a.id !== 'go') return
      const n = await api.applyChanges(tab.profileId, req, p.token)
      if (n.undo) set((s) => ({ undos: { ...s.undos, [keyId]: [...(s.undos[keyId] ?? []), n.undo].slice(-50) } }))
      else set((s) => ({ undos: { ...s.undos, [keyId]: [] } })) // an earlier save must not be taken back past this one
      toast('info', `${n.count} perubahan tersimpan.`, n.undo ? 'Salah simpan? Klik Urungkan di atas tabelnya.' : `Yang ini tidak bisa diurungkan: ${n.why}.`)
      setEdits(none())
      setSavedJob(jobId ?? '')
      patchTab(tabId, { pending: 0, count: null })
      browse(tabId)
    } catch (e) {
      const x = e as { code?: string }
      if (x.code === 'key-not-unique') setChoosing({ then: [], problem: errorText(e as never) })
      else if (x.code === 'read-only') { if (await unlockWrites(tab.profileId)) toast('info', 'Kunci dibuka selama 15 menit. Silakan simpan lagi.') } else showError(e)
    } finally {
      setApplying(false)
    }
  }
  const undoable = useApp((s) => s.undos[keyId]?.length ?? 0)
  const undo = async () => {
    setApplying(true)
    try {
      if (!(await undoSave(tab.profileId, keyId))) return
      setSavedJob(jobId ?? '')
      patchTab(tabId, { count: null })
      browse(tabId)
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
        <button className="tool" aria-pressed={filtering} disabled={!structure} onClick={() => setFiltering(!filtering)}><FilterIcon size={14} />Saring{request.filters.length > 0 && ` (${request.filters.length})`}</button>
        <button className="tool" disabled={!shown || !r?.rowCount} onClick={() => setExporting(true)}>Export…</button>{tab.ref.kind === 'table' && <button className="tool" onClick={() => importInto(tab.profileId, tab.ref)}>Import…</button>}
        {canEdit && <button className="tool" disabled={!shown || frozen} onClick={() => setEdits((e) => ({ ...e, added: [...e.added, new Map()] }))}><Plus size={14} />Tambah baris</button>}
        {pending > 0 && <><button className="btn btn-primary" disabled={applying} onClick={() => void apply()}>Cek dan simpan ({pending})…</button><button className="btn" disabled={applying} onClick={() => setEdits(none())}>Buang</button></>}
        {undoable > 0 && pending === 0 && <button className="tool" disabled={frozen || isBusy(job)} title={`Kembalikan isi sebelum simpanan terakhir di tabel ini. Masih bisa ${undoable} kali, sampai DBNyawit ditutup.`} onClick={() => void undo()}><Undo2 size={14} />Urungkan</button>}
        {isBusy(job) && <button className="tool" onClick={() => cancelTable(tab.id)}><Square size={12} />Stop</button>}
        <span className="flex-1" />
        {canEdit && !ownKey && <button className="tool max-w-60 min-w-0 shrink" disabled={applying} title={chosen.length ? `Baris dicari lewat: ${chosen.join(', ')}. Klik buat menggantinya.` : 'Tabel ini tidak punya primary key. Pilih kolom acuan supaya barisnya bisa diubah.'}
          onClick={() => setChoosing({ then: [] })}><KeyRound size={14} className="shrink-0" /><span className="truncate">{chosen.length ? `Acuan: ${chosen.join(', ')}` : 'Pilih kolom acuan…'}</span></button>}
        {tab.unstable && pending === 0 && <span className="text-warn px-2 truncate min-w-0" title="Tanpa unique key: urutan halaman tidak dijamin. Kalau datanya berubah, baris bisa muncul dua kali atau terlewat antarhalaman.">Tanpa unique key: urutan halaman tidak dijamin</span>}
        <button className="tool px-1.5" aria-label="Halaman sebelumnya" disabled={request.page === 0 || isBusy(job)} onClick={() => browse(tab.id, { page: request.page - 1 })}><ChevronLeft size={16} /></button>
        <span className="tabular-nums whitespace-nowrap">{r && shown ? (r.rowCount ? `${(start + 1).toLocaleString('id-ID')}–${(start + r.rowCount).toLocaleString('id-ID')}` : '0') : '…'}{total !== null && ` dari ${BigInt(total).toLocaleString('id-ID')}`}</span>
        <button className="tool px-1.5" aria-label="Halaman berikutnya" disabled={!more || isBusy(job)} onClick={() => browse(tab.id, { page: request.page + 1 })}><ChevronRight size={16} /></button>
        {total === null && <button className="tool" disabled={isBusy(counting)} title="Menjalankan COUNT(*), bisa lama di tabel besar" onClick={() => countRows(tab.id)}>{isBusy(counting) ? 'Menghitung…' : 'Hitung baris'}</button>}
      </div>
      {filtering && structure && <Filters key={JSON.stringify(request.filters)} tab={tab} columns={structure.columns} onClose={() => setFiltering(false)} />}
      <div className="flex-1 min-h-0 relative" aria-busy={frozen}>
        {active && shown?.error && <div className="p-4"><p className="text-danger whitespace-pre-line select-text">{errorText({ ...shown.error, help: undefined })}</p><Plain text={shown.error.help} /><button className="btn mt-3" onClick={() => browse(tab.id)}>Coba lagi</button></div>}
        {active && r && shown && !shown.error && (r.rowCount + edits.added.length > 0
          ? <Grid key={job!.id} jobId={job!.id} result={0} columns={r.columns} rowCount={r.rowCount} firstRow={start} sorts={request.sorts} onSort={sort} onSelection={setRows} edit={edit} layout={tab.id} source={{ profileId: tab.profileId, ref: tab.ref }} />
          : <p className="p-4 text-muted">{request.filters.length ? 'Tidak ada baris yang cocok dengan saringan.' : request.page ? 'Sudah tidak ada baris lagi.' : 'Tabel ini kosong.'}</p>)}
        {isBusy(job) && <p className="p-4 text-muted">Memuat… <Elapsed job={job!} /></p>}
      </div>
      {choosing && structure && r && job && <KeyDialog columns={structure.columns} jobId={job.id} rowCount={r.rowCount} initial={chosen} problem={choosing.problem} onClose={() => setChoosing(null)} onChoose={(key) => {
        set((s) => ({ rowKeys: { ...s.rowKeys, [keyId]: key } }))
        const { then } = choosing
        setChoosing(null)
        setTimeout(() => then.forEach((f) => f())) // after the dialog has given the focus back
      }} />}
      {exporting && r && <ExportDialog onClose={() => setExporting(false)} scopes={[
        { id: 'table', table: tab.ref.kind === 'table', label: request.filters.length ? 'Semua baris yang cocok dengan saringan, dibaca dari server' : 'Seluruh tabel, dibaca dari server', start: (o) => api.exportTable(tab.profileId, request, o) },
        { id: 'page', label: `Halaman ini (${r.rowCount.toLocaleString('id-ID')} baris)`, start: (csv) => api.exportResult({ jobId: job!.id, result: 0, rows: null, name: tab.title, csv }) },
        ...(rows ? [{ id: 'sel', label: `${rows.length.toLocaleString('id-ID')} baris terpilih`, start: (csv: Parameters<typeof api.exportTable>[2]) => api.exportResult({ jobId: job!.id, result: 0, rows, name: tab.title, csv }) }] : []),
      ]} />}
    </>
  )
}

function Table({ head, rows, label }: { head: string[]; rows: ReactNode[][]; label: string }) {
  if (!rows.length) return <p className="text-muted">Tidak ada</p>
  return (
    <table className="border-collapse select-text" aria-label={label}>
      <thead><tr>{head.map((h) => <th key={h} aria-label={h || 'Aksi'} className="text-left font-semibold px-2.5 py-1 border border-line bg-bg whitespace-nowrap">{h}</th>)}</tr></thead>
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
    { label: 'Ubah tipe, NULL, atau default…', disabled: c.computed, why: 'Generated column diubah lewat SQL', run: () => open('change-column', { column: c }) },
    { label: 'Ganti nama kolom…', run: () => open('rename-column', { name: c.name }) }, null, { label: 'Hapus kolom…', danger: true, run: () => open('drop-column', { name: c.name }) }])
  const more = (label: string, on: (e: MouseEvent) => void) => <button className="tool h-5 px-1" aria-label={label} onClick={on}><MoreHorizontal size={14} /></button>
  const title = (t: string, ...adds: [string, DesignKind][]) => (
    <div className="flex items-center gap-2 mb-2"><h3 className="font-semibold">{t}</h3>{table && adds.map(([l, k]) => <button key={k} className="tool" onClick={() => open(k)}><Plus size={14} />{l}</button>)}</div>
  )
  return (
    <div className="flex-1 overflow-auto p-4 flex flex-col gap-5">
      <section>{title('Kolom', ['Tambah kolom', 'add-column'])}
        <Table label="Kolom" head={['#', 'Nama', 'Tipe', 'NULL', 'Default', 'Key', 'Lainnya', 'Komentar', '']} rows={s.columns.map((c) => [String(c.ordinal), c.name, c.type, c.nullable ? 'ya' : 'tidak', c.default, key.has(c.name) ? 'PRIMARY' : '', [c.identity && 'nomor otomatis', c.computed && 'dihitung server'].filter(Boolean).join(', '), c.comment, table && more(`Ubah ${c.name}`, columnMenu(c))])} /></section>
      <section>{key.size ? title('Key dan index', ['Tambah index', 'add-index']) : title('Key dan index', ['Tambah index', 'add-index'], ['Tambah primary key', 'add-primary-key'])}
        <Table label="Index" head={['Nama', 'Jenis', 'Kolom', 'Kolom tambahan', 'Tipe', '']} rows={s.indexes.map((i) => [i.name, i.primary ? 'primary key' : i.unique ? 'unik' : 'index', i.columns.join(', ') + (i.partial ? ' (sebagian)' : ''), i.included.join(', '), i.type.toLowerCase(), table && more(`Ubah ${i.name}`, menu([{ label: i.primary ? 'Hapus primary key…' : 'Hapus index…', danger: true, run: () => open('drop-index', { name: i.name }) }]))])} /></section>
      <section>{title('Foreign key', ['Tambah foreign key', 'add-foreign-key'])}
        <Table label="Foreign key" head={['Nama', 'Kolom', 'Mengacu ke', 'Waktu diubah', 'Waktu dihapus', '']} rows={s.foreignKeys.map((f) => [f.name, f.columns.join(', '), `${f.refSchema}.${f.refTable} (${f.refColumns.join(', ')})`, f.onUpdate, f.onDelete, table && more(`Ubah ${f.name}`, menu([{ label: 'Hapus foreign key…', danger: true, run: () => open('drop-foreign-key', { name: f.name }) }]))])} />
      </section>
      <section>{title('Check constraint', ['Tambah check', 'add-check'])}
        <Table label="Check constraint" head={['Nama', 'Kondisi', 'Status']} rows={s.checks.map((c) => [c.name, c.detail, c.disabled ? 'nonaktif' : 'berlaku'])} /></section>
      <section>{title('Trigger')}
        <Table label="Trigger" head={['Nama', 'Jalan saat', 'Status']} rows={s.triggers.map((x) => [x.name, x.detail, x.disabled ? 'nonaktif' : 'aktif'])} /></section>
    </div>
  )
}

function Ddl({ tab }: { tab: TableTab }) {
  const version = useApp((s) => s.metadataVersion[tab.profileId])
  const [d, setD] = useState<{ ddl: string; note: string; error?: string } | null>(null)
  const { profileId, ref } = tab
  useEffect(() => { let on = true; api.definition(profileId, ref).then((x) => on && setD(x), (e) => on && setD({ ddl: '', note: '', error: errorText(e) })); return () => { on = false } }, [profileId, ref, version])
  if (!d) return <p className="p-4 text-muted">Memuat…</p>
  if (d.error) return <p className="p-4 text-danger whitespace-pre-line select-text">{d.error}</p>
  return (
    <div className="flex flex-col flex-1 min-h-0">
      <div className="flex items-center gap-1 px-2 h-10 border-b border-line shrink-0">
        <button className="tool" onClick={() => copy(d.ddl, 'Definisi')}>Salin</button>
        <button className="tool" onClick={() => newSql({ text: d.ddl, profileId, database: ref.database })}>Buka di editor</button>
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
      <div className="flex items-center border-b border-line shrink-0 bg-bg" role="tablist" aria-label="Tampilan tabel">
        {views.map((v) => <button key={v} role="tab" aria-selected={view === v} className="subtab" onClick={() => patchTab(id, { view: v })}>{{ data: 'Data', structure: 'Struktur', ddl: 'DDL' }[v]}</button>)}
        <span className="flex-1" /><span className="text-muted px-3 truncate select-text">{[ref.database, ref.schema, ref.name].filter(Boolean).join('.')}</span>
      </div>
      {browsable && (tab.job || view === 'data') && <div className={live && view === 'data' ? 'contents' : 'hidden'}><Data tab={tab} structure={s} active={active && live && view === 'data'} /></div>}
      {!live ? <div className="p-4"><p className="mb-3 text-muted">Koneksi ini sudah ditutup.</p><button className="btn" onClick={() => browse(id)}>Sambungkan dan muat ulang</button></div>
        : view === 'data' ? null
        : view === 'ddl' ? (active && <Ddl tab={tab} />)
        : s ? <StructureView s={s} profileId={profileId} /> : <p className={`p-4 whitespace-pre-line ${error ? 'text-danger select-text' : 'text-muted'}`}>{error || 'Memuat…'}</p>}
    </div>
  )
}
