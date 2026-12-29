import { JOB } from '../../app/words'
import { ChevronDown, Play, Sprout, Square, StepForward } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api, type Job, type Profile } from '../../bindings/api'
import { changeSettings, cancelRun, composeQuery, format, goToLine, run, setTarget, transaction } from '../../app/actions'
import { editorOf } from '../../app/editors'
import { showMenu } from '../../components/Menu'
import { Plain } from '../../components/Plain'
import { Splitter } from '../../components/Splitter'
import { connected, errorText, isBusy, isFinal, set, useApp, type SqlTab } from '../../stores/app'
import { duration } from '../results/cells'
import { ExportDialog } from '../results/ExportDialog'
import { Grid } from '../results/Grid'
import { Editor, markErrorLine } from './Editor'

export const jobTone = (j: Job) => (j.state === 'completed' ? 'text-ok' : j.state === 'failed' || j.state === 'unknown-outcome' ? 'text-danger' : j.state === 'cancelled' || j.state === 'cancel-requested' ? 'text-warn' : 'text-accent')

export function Elapsed({ job }: { job: Job }) {
  const [now, tick] = useState(() => Date.now())
  const busy = isBusy(job)
  useEffect(() => {
    if (!busy) return
    const t = setInterval(() => tick(Date.now()), 100)
    return () => clearInterval(t)
  }, [busy])
  return <span className="tabular-nums">{duration(busy ? Math.max(job.elapsedMs, now - Date.parse(job.startedAt)) : job.elapsedMs)}</span>
}

function Target({ tab }: { tab: SqlTab }) {
  const profiles = useApp((s) => s.profiles)
  const live = useApp((s) => connected(s, tab.profileId))
  const [dbs, setDbs] = useState<string[]>([])
  const busy = isBusy(tab.job)
  useEffect(() => {
    let on = true
    if (live) api.databases(tab.profileId, false).then((l) => on && setDbs(l.items), () => {})
    return () => { on = false }
  }, [live, tab.profileId])
  const list = live ? (tab.database && !dbs.includes(tab.database) ? [tab.database, ...dbs] : dbs) : tab.database ? [tab.database] : []
  return (
    <>
      <select className="field w-44" aria-label="Koneksi" value={tab.profileId} disabled={busy} onChange={(e) => void setTarget(tab.id, e.target.value, '')}>
        <option value="">Tanpa koneksi</option>
        {profiles.map((p: Profile) => <option key={p.id} value={p.id}>{p.name}</option>)}
      </select>
      <select className="field w-40" aria-label="Database" value={tab.database} disabled={busy || !live} onChange={(e) => void setTarget(tab.id, tab.profileId, e.target.value)}>
        {!tab.database && <option value="">(default)</option>}
        {list.map((d) => <option key={d}>{d}</option>)}
      </select>
    </>
  )
}

function Tx({ tab }: { tab: SqlTab }) {
  const s = tab.session
  if (!s?.open) return null
  const busy = isBusy(tab.job)
  const open = s.tx !== 'none'
  return (
    <>
      <button className="tool" disabled={busy} aria-haspopup="menu" onClick={(e) => {
        const r = e.currentTarget.getBoundingClientRect()
        showMenu(r.left, r.bottom, [
          { label: 'Auto-commit', checked: s.autoCommit, disabled: open, why: 'Commit atau rollback dulu', run: () => transaction(tab.id, s.autoCommit ? 'autocommit-off' : 'autocommit-on') },
          { label: 'Mulai transaksi', disabled: s.tx === 'active', why: 'Sudah ada transaksi yang terbuka', run: () => transaction(tab.id, 'begin') },
        ])
      }}>
        <span className={open ? 'text-warn font-semibold' : ''}>{s.tx === 'active' ? 'Transaksi terbuka' : s.tx === 'unknown' ? 'Transaksi mungkin terbuka' : s.autoCommit ? 'Auto-commit' : 'Commit manual'}</span><ChevronDown size={13} />
      </button>
      {open && <><button className="btn" disabled={busy} onClick={() => transaction(tab.id, 'commit')}>Commit</button><button className="btn btn-danger" disabled={busy} onClick={() => transaction(tab.id, 'rollback')}>Rollback</button></>}
    </>
  )
}

function Results({ tab }: { tab: SqlTab }) {
  const job = tab.job
  const [view, setView] = useState<number | 'messages'>(0)
  const [rows, setRows] = useState<number[] | null>(null)
  const [exporting, setExporting] = useState(false)
  const jobId = job?.id
  const count = job?.results.length ?? 0
  const done = isFinal(job), failed = !!job?.error
  // Show the error when there is one, otherwise the first result.
  useEffect(() => { setView(0); setRows(null) }, [jobId])
  useEffect(() => { if (done && (failed || count === 0)) setView('messages') }, [jobId, done, failed, count])
  if (!job) return <p className="p-4 text-muted">Hasilnya muncul di sini. Ctrl+Enter menjalankan teks yang dipilih atau perintah di kursor.</p>
  const shown = view === 'messages' || !job.results[view] ? 'messages' : view
  const r = shown === 'messages' ? null : job.results[shown]!
  const warnings = job.messages.filter((m) => m.severity !== 'info').length + (job.error ? 1 : 0)
  return (
    <div className="flex flex-col h-full min-h-0">
      <div className="flex items-center border-b border-line bg-bg shrink-0 overflow-x-auto" role="tablist" aria-label="Hasil">
        {job.results.map((x, i) => (
          <button key={i} role="tab" aria-selected={shown === i} className="subtab" onClick={() => { setView(i); setRows(null) }}>
            Hasil {i + 1} <span className="text-muted">({x.rowCount.toLocaleString('id-ID')}{x.truncated ? '+' : ''})</span></button>
        ))}
        <button role="tab" aria-selected={shown === 'messages'} className="subtab" onClick={() => setView('messages')}>Pesan{warnings > 0 && <span className={job.error ? 'text-danger' : 'text-warn'}> ({warnings})</span>}</button>
        <span className="flex-1" />
        {r?.truncated && <span className="text-warn px-2 whitespace-nowrap" title="Query-nya sendiri tidak diubah. Lewat Export kamu bisa ambil semua baris, atau naikkan batasnya di Pengaturan.">Cuma sebagian: kena {r.truncated}</span>}
        {r && <button className="tool mr-1" disabled={!done || r.rowCount === 0} onClick={() => setExporting(true)}>Export…</button>}
      </div>
      <div className="flex-1 min-h-0">
        {r && r.rowCount > 0 && <Grid key={`${job.id}-${shown}`} jobId={job.id} result={shown as number} columns={r.columns} rowCount={r.rowCount} onSelection={setRows} layout={`${tab.id}/${shown}`} source={{ profileId: tab.profileId, ref: null }} />}
        {r && r.rowCount === 0 && <p className="p-4 text-muted">{done ? 'Tidak ada baris. ' : ''}Kolom: {r.columns.map((c) => c.name).join(', ')}</p>}
        {!r && (
          <div className="h-full overflow-auto p-3 font-mono text-xs select-text" role="log">
            {job.error && (
              <div className="mb-3 pb-3 border-b border-line">
                <p className="text-danger whitespace-pre-wrap">{errorText({ ...job.error, help: undefined })}</p>
                <Plain text={job.error.help} />
                {!!job.error.line && <button className="btn mt-2 font-sans" onClick={() => goToLine(tab.id, job.error!.line!)}>Ke baris {job.error.line}</button>}
              </div>
            )}
            {job.messages.map((m, i) => (<div key={i}>
              <p className={`whitespace-pre-wrap ${m.severity === 'error' ? 'text-danger' : m.severity === 'warning' ? 'text-warn' : ''}`}>
                {job.units > 1 && <span className="text-muted">[{m.unit}] </span>}{m.text}{!!m.line && <span className="text-muted"> (baris {m.line})</span>}</p>{m.help && m.help !== job.error?.help && <Plain text={m.help} />}</div>
            ))}
            <p className={`mt-2 ${jobTone(job)}`}>{JOB[job.state]}{job.units > 1 && `, ${job.unitsDone} dari ${job.units} perintah`}, <Elapsed job={job} /></p>
          </div>
        )}
      </div>
      {exporting && r && <ExportDialog onClose={() => setExporting(false)} scopes={[
        { id: 'all', label: `Semua ${r.rowCount.toLocaleString('id-ID')} baris yang sudah dimuat${r.truncated ? ' (hasilnya cuma sebagian)' : ''}`, start: (csv) => api.exportResult({ jobId: job.id, result: shown as number, rows: null, name: tab.title.replace(/\.sql$/i, ''), csv }) },
        ...(r.rerun && r.truncated ? [{ id: 'query', label: 'Semua baris: query dijalankan ulang di koneksi terpisah', start: (csv: Parameters<typeof api.exportResult>[0]['csv']) => api.exportQuery(tab.profileId, job.database, { jobId: job.id, result: shown as number, rows: null, name: tab.title.replace(/\.sql$/i, ''), csv }) }] : []),
        ...(rows ? [{ id: 'sel', label: `${rows.length.toLocaleString('id-ID')} baris terpilih`, start: (csv: Parameters<typeof api.exportResult>[0]['csv']) => api.exportResult({ jobId: job.id, result: shown as number, rows, name: tab.title.replace(/\.sql$/i, ''), csv }) }] : []),
      ]} />}
    </div>
  )
}

export function SqlTabView({ tab, active }: { tab: SqlTab; active: boolean }) {
  const engine = useApp((s) => s.conns[tab.profileId]?.info?.engine ?? s.profiles.find((p) => p.id === tab.profileId)?.engine)
  const ratio = useApp((s) => s.settings.editorRatio)
  const box = useRef<HTMLDivElement>(null)
  const busy = isBusy(tab.job)
  const line = isFinal(tab.job) ? (tab.job?.error?.line ?? 0) : 0
  const jobId = tab.job?.id
  useEffect(() => { const v = editorOf(tab.id); if (v) markErrorLine(v, line) }, [tab.id, jobId, line])
  const save = () => { if (useApp.getState().ready) void changeSettings({}) }
  const setRatio = (f: (r: number) => number) => set((s) => ({ settings: { ...s.settings, editorRatio: Math.max(0.15, Math.min(0.85, f(s.settings.editorRatio))) } }))
  return (
    <div className={active ? 'flex flex-col h-full min-h-0' : 'hidden'} role="tabpanel" aria-label={tab.title}>
      <div className="flex items-center gap-1 px-2 h-10 border-b border-line shrink-0 overflow-x-auto">
        <button className="btn btn-primary" disabled={busy} title="Jalankan teks yang dipilih atau perintah di kursor (Ctrl+Enter)" onClick={() => void run(tab.id, false)}><Play size={13} />Jalankan</button>
        <button className="tool" disabled={busy} title="Jalankan seluruh skrip (Ctrl+Shift+Enter)" onClick={() => void run(tab.id, true)}><StepForward size={14} />Jalankan skrip</button>
        <button className="tool" disabled={!busy || tab.job?.state === 'cancel-requested'} title="Minta server berhenti (Ctrl+Shift+Backspace)" onClick={() => cancelRun(tab.id)}><Square size={12} />Stop</button>
        <span className="w-px h-5 bg-line mx-1 shrink-0" />
        <Target tab={tab} />
        <button className="tool" title="Rapikan teks yang dipilih atau semuanya (Ctrl+Shift+F)" onClick={() => format(tab.id)}>Rapikan</button>
        <button className="tool" title="Susun SELECT dan JOIN dengan mencentang tabel dan kolom" onClick={() => composeQuery()}><Sprout size={14} />Rakit query</button>
        <span className="flex-1" />
        <Tx tab={tab} />
      </div>
      <div ref={box} className="flex flex-col flex-1 min-h-0">
        <div style={{ height: `${ratio * 100}%` }} className="shrink-0 min-h-0"><Editor id={tab.id} initial={tab.initial} engine={engine} active={active} /></div>
        <Splitter axis="y" label="Ubah tinggi editor dan hasil" onDrag={(d) => setRatio((r) => r + d / (box.current?.clientHeight || 600))} onEnd={save} onReset={() => { setRatio(() => 0.45); save() }} />
        <div className="flex-1 min-h-0 bg-panel">{active && <Results tab={tab} />}</div>
      </div>
    </div>
  )
}
