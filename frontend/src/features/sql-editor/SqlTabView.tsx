import { ChevronDown, Play, Square, StepForward } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api, type Job, type Profile } from '../../bindings/api'
import { cancelRun, format, goToLine, run, setTarget, transaction } from '../../app/actions'
import { editorOf } from '../../app/editors'
import { showMenu } from '../../components/Menu'
import { Splitter } from '../../components/Splitter'
import { connected, errorText, isBusy, isFinal, set, useApp, type SqlTab } from '../../stores/app'
import { duration } from '../results/cells'
import { ExportDialog } from '../results/ExportDialog'
import { Grid } from '../results/Grid'
import { Editor, markErrorLine } from './Editor'

const STATE: Record<Job['state'], string> = {
  queued: 'Waiting for a free slot', running: 'Running', streaming: 'Receiving rows', 'cancel-requested': 'Stop requested, waiting for the server',
  completed: 'Completed', failed: 'Failed', cancelled: 'Cancelled', 'unknown-outcome': 'Outcome unknown',
}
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
      <select className="field w-44" aria-label="Connection" value={tab.profileId} disabled={busy} onChange={(e) => void setTarget(tab.id, e.target.value, '')}>
        <option value="">No connection</option>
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
          { label: 'Auto-commit', checked: s.autoCommit, disabled: open, why: 'Commit or roll back first', run: () => transaction(tab.id, s.autoCommit ? 'autocommit-off' : 'autocommit-on') },
          { label: 'Begin transaction', disabled: s.tx === 'active', why: 'A transaction is already open', run: () => transaction(tab.id, 'begin') },
        ])
      }}>
        <span className={open ? 'text-warn font-semibold' : ''}>{s.tx === 'active' ? 'Transaction open' : s.tx === 'unknown' ? 'Transaction may be open' : s.autoCommit ? 'Auto-commit' : 'Manual commit'}</span><ChevronDown size={13} />
      </button>
      {open && <><button className="btn" disabled={busy} onClick={() => transaction(tab.id, 'commit')}>Commit</button><button className="btn btn-danger" disabled={busy} onClick={() => transaction(tab.id, 'rollback')}>Roll back</button></>}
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
  if (!job) return <p className="p-4 text-muted">Results appear here. Ctrl+Enter runs the selection or the statement at the cursor.</p>
  const shown = view === 'messages' || !job.results[view] ? 'messages' : view
  const r = shown === 'messages' ? null : job.results[shown]!
  const warnings = job.messages.filter((m) => m.severity !== 'info').length + (job.error ? 1 : 0)
  return (
    <div className="flex flex-col h-full min-h-0">
      <div className="flex items-center border-b border-line bg-bg shrink-0 overflow-x-auto" role="tablist" aria-label="Results">
        {job.results.map((x, i) => (
          <button key={i} role="tab" aria-selected={shown === i} className="subtab" onClick={() => { setView(i); setRows(null) }}>
            Result {i + 1} <span className="text-muted">({x.rowCount.toLocaleString()}{x.truncated ? '+' : ''})</span></button>
        ))}
        <button role="tab" aria-selected={shown === 'messages'} className="subtab" onClick={() => setView('messages')}>Messages{warnings > 0 && <span className={job.error ? 'text-danger' : 'text-warn'}> ({warnings})</span>}</button>
        <span className="flex-1" />
        {r?.truncated && <span className="text-warn px-2 whitespace-nowrap" title="The query itself was not changed. Export offers every row, or raise the row limit in Settings.">Partial: stopped at the {r.truncated}</span>}
        {r && <button className="tool mr-1" disabled={!done || r.rowCount === 0} onClick={() => setExporting(true)}>Export…</button>}
      </div>
      <div className="flex-1 min-h-0">
        {r && r.rowCount > 0 && <Grid key={`${job.id}-${shown}`} jobId={job.id} result={shown as number} columns={r.columns} rowCount={r.rowCount} onSelection={setRows} layout={`${tab.id}/${shown}`} source={{ profileId: tab.profileId, ref: null }} />}
        {r && r.rowCount === 0 && <p className="p-4 text-muted">{done ? 'No rows. ' : ''}Columns: {r.columns.map((c) => c.name).join(', ')}</p>}
        {!r && (
          <div className="h-full overflow-auto p-3 font-mono text-xs select-text" role="log">
            {job.error && (
              <div className="mb-3 pb-3 border-b border-line">
                <p className="text-danger whitespace-pre-wrap">{errorText(job.error)}</p>
                {!!job.error.line && <button className="btn mt-2 font-sans" onClick={() => goToLine(tab.id, job.error!.line!)}>Go to line {job.error.line}</button>}
              </div>
            )}
            {job.messages.map((m, i) => (
              <p key={i} className={`whitespace-pre-wrap ${m.severity === 'error' ? 'text-danger' : m.severity === 'warning' ? 'text-warn' : ''}`}>
                {job.units > 1 && <span className="text-muted">[{m.unit}] </span>}{m.text}{!!m.line && <span className="text-muted"> (line {m.line})</span>}</p>
            ))}
            <p className={`mt-2 ${jobTone(job)}`}>{STATE[job.state]}{job.units > 1 && `, ${job.unitsDone} of ${job.units} statements`}, <Elapsed job={job} /></p>
          </div>
        )}
      </div>
      {exporting && r && <ExportDialog onClose={() => setExporting(false)} scopes={[
        { id: 'all', label: `All ${r.rowCount.toLocaleString()} loaded rows${r.truncated ? ' (the result is partial)' : ''}`, start: (csv) => api.exportResult({ jobId: job.id, result: shown as number, rows: null, name: tab.title.replace(/\.sql$/i, ''), csv }) },
        ...(r.rerun && r.truncated ? [{ id: 'query', label: 'Every row: runs the query again, on a separate connection', start: (csv: Parameters<typeof api.exportResult>[0]['csv']) => api.exportQuery(tab.profileId, job.database, { jobId: job.id, result: shown as number, rows: null, name: tab.title.replace(/\.sql$/i, ''), csv }) }] : []),
        ...(rows ? [{ id: 'sel', label: `${rows.length.toLocaleString()} selected rows`, start: (csv: Parameters<typeof api.exportResult>[0]['csv']) => api.exportResult({ jobId: job.id, result: shown as number, rows, name: tab.title.replace(/\.sql$/i, ''), csv }) }] : []),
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
  const save = () => { if (useApp.getState().ready) api.updateSettings(useApp.getState().settings).catch(() => {}) }
  const setRatio = (f: (r: number) => number) => set((s) => ({ settings: { ...s.settings, editorRatio: Math.max(0.15, Math.min(0.85, f(s.settings.editorRatio))) } }))
  return (
    <div className={active ? 'flex flex-col h-full min-h-0' : 'hidden'} role="tabpanel" aria-label={tab.title}>
      <div className="flex items-center gap-1 px-2 h-10 border-b border-line shrink-0 overflow-x-auto">
        <button className="btn btn-primary" disabled={busy} title="Run the selection or the statement at the cursor (Ctrl+Enter)" onClick={() => void run(tab.id, false)}><Play size={13} />Run</button>
        <button className="tool" disabled={busy} title="Run the whole script (Ctrl+Shift+Enter)" onClick={() => void run(tab.id, true)}><StepForward size={14} />Run script</button>
        <button className="tool" disabled={!busy || tab.job?.state === 'cancel-requested'} title="Ask the server to stop (Ctrl+Shift+Backspace)" onClick={() => cancelRun(tab.id)}><Square size={12} />Stop</button>
        <span className="w-px h-5 bg-line mx-1 shrink-0" />
        <Target tab={tab} />
        <button className="tool" title="Format the selection or the whole text (Ctrl+Shift+F)" onClick={() => format(tab.id)}>Format</button>
        <span className="flex-1" />
        <Tx tab={tab} />
      </div>
      <div ref={box} className="flex flex-col flex-1 min-h-0">
        <div style={{ height: `${ratio * 100}%` }} className="shrink-0 min-h-0"><Editor id={tab.id} initial={tab.initial} engine={engine} active={active} /></div>
        <Splitter axis="y" label="Resize editor and results" onDrag={(d) => setRatio((r) => r + d / (box.current?.clientHeight || 600))} onEnd={save} onReset={() => { setRatio(() => 0.45); save() }} />
        <div className="flex-1 min-h-0 bg-panel">{active && <Results tab={tab} />}</div>
      </div>
    </div>
  )
}
