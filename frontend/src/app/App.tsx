import { Circle, FilePlus2, FolderOpen, History, Lock, LockOpen, Plus, Save, Settings as Gear, Table2, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { api, on, type ConnState, type Job, type Transfer } from '../bindings/api'
import { DialogHost, Toasts } from '../components/Overlay'
import { Boundary } from '../components/Boundary'
import { MenuHost, showMenu, type MenuEntry } from '../components/Menu'
import { Splitter } from '../components/Splitter'
import { DesignDialog } from '../features/table-designer/DesignDialog'
import { Tools } from '../features/Tools'
import { progress, report } from '../features/transfer/report'
import { ConnectionDialog } from '../features/connections/ConnectionDialog'
import { Explorer } from '../features/explorer/Explorer'
import { rowsText } from '../features/results/cells'
import { Panels } from '../features/settings/Panels'
import { Elapsed, SqlTabView } from '../features/sql-editor/SqlTabView'
import { TableTabView } from '../features/table-viewer/TableTabView'
import { activeTab, applyJob, envLabel, get, isBusy, isFinal, set, useApp, type Tab } from '../stores/app'
import { openTool, showError } from '../stores/ui'
import { cancelRun, checkExternalChange, closeTab, lockWrites, mayCheck, newSql, explain, exportProfiles, importProfiles, keepQuery, openFile, openRecent, persistTabs, renameTab, requestQuit, restoreTabs, run, runFile, save, unlockWrites } from './actions'
import { handleKey, keysOf, openPanel } from './shortcuts'

let started = false
async function start() {
  if (started) return
  started = true
  on<ConnState>('connection', (s) => {
    set((a) => ({ conns: { ...a.conns, [s.profileId]: s }, tabs: s.status === 'connected' ? a.tabs : a.tabs.map((t) => (t.type === 'sql' && t.profileId === s.profileId ? { ...t, session: null } : t)) }))
  })
  on<Job>('job', applyJob)
  on<string>('metadata', (id) => set((s) => ({ metadataVersion: { ...s.metadataVersion, [id]: (s.metadataVersion[id] ?? 0) + 1 } })))
  on<Transfer>('transfer', (t) => {
    set((s) => ({ transfers: s.transfers.some((x) => x.id === t.id) ? s.transfers.map((x) => (x.id === t.id ? t : x)) : [...s.transfers, t] }))
    if (t.state === 'running') return
    report(t)
    setTimeout(() => set((s) => ({ transfers: s.transfers.filter((x) => x.id !== t.id) })), 4000)
  })
  on('close-request', () => void requestQuit().catch(showError))
  const b = await api.boot()
  set({ ready: true, version: b.version, os: b.os, canSavePassword: b.canSavePassword, settings: b.settings, profiles: b.profiles, recent: b.recent, conns: Object.fromEntries(b.states.map((s) => [s.profileId, s])) })
  await restoreTabs(b.tabs)
}

function useTheme() {
  const { theme, fontSize, editorFontSize } = useApp((s) => s.settings)
  useEffect(() => {
    const m = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => { document.documentElement.dataset.theme = theme === 'system' ? (m.matches ? 'dark' : 'light') : theme }
    apply()
    m.addEventListener('change', apply)
    return () => m.removeEventListener('change', apply)
  }, [theme])
  useEffect(() => {
    document.documentElement.style.setProperty('--ui-size', `${fontSize}px`)
    document.documentElement.style.setProperty('--editor-size', `${editorFontSize}px`)
  }, [fontSize, editorFontSize])
}

function MenuBar() {
  const recent = useApp((s) => s.recent)
  const tab = useApp(activeTab)
  const sql = tab?.type === 'sql'
  const at = (e: { currentTarget: HTMLElement }, items: MenuEntry[]) => { const r = e.currentTarget.getBoundingClientRect(); showMenu(r.left, r.bottom + 2, items) }
  return (
    <header className="flex items-center gap-0.5 h-10 px-2 border-b border-line bg-panel shrink-0">
      <span className="font-semibold px-2">DBNyawit</span>
      <button className="tool" aria-haspopup="menu" onClick={(e) => at(e, [
        { label: 'New SQL tab', hint: keysOf('new-tab'), run: () => void newSql() }, { label: 'New connection…', run: () => set({ editing: {} }) }, null,
        { label: 'Open SQL file…', hint: keysOf('open'), run: () => openFile() }, ...recent.slice(0, 8).map((r) => ({ label: r.path.length > 60 ? '…' + r.path.slice(-58) : r.path, run: () => openRecent(r.path) })), null,
        { label: 'Run SQL file…', run: () => runFile() }, null,
        { label: 'Save', hint: keysOf('save'), disabled: !sql, why: 'No SQL tab is active', run: () => void save(tab!.id) }, { label: 'Save as…', hint: keysOf('save-as'), disabled: !sql, why: 'No SQL tab is active', run: () => void save(tab!.id, true) }, null,
        { label: 'Export connections…', run: () => exportProfiles() }, { label: 'Import connections…', run: () => importProfiles() }, null,
        { label: 'Quit', run: () => void requestQuit().catch(showError) }])}>File</button>
      <button className="tool" aria-haspopup="menu" onClick={(e) => at(e, [
        { label: 'Run', hint: keysOf('run'), disabled: !sql, why: 'No SQL tab is active', run: () => void run(tab!.id, false) }, { label: 'Run script', hint: keysOf('run-script'), disabled: !sql, why: 'No SQL tab is active', run: () => void run(tab!.id, true) },
        { label: 'Stop', hint: keysOf('stop'), disabled: !sql || !isBusy(tab.job), why: 'Nothing is running', run: () => cancelRun(tab!.id) },
        { label: 'Show estimated plan', hint: keysOf('plan'), disabled: !sql, why: 'No SQL tab is active', run: () => explain(tab!.id) }, null, { label: 'Save query…', disabled: !sql, why: 'No SQL tab is active', run: () => keepQuery(tab!.id) },
        { label: 'Saved queries…', run: () => openTool({ kind: 'saved' }) }, { label: 'Query history…', run: () => openPanel('history') }])}>Query</button>
      <button className="tool" aria-haspopup="menu" onClick={(e) => at(e, [
        { label: 'All commands…', hint: keysOf('commands'), run: () => openTool({ kind: 'palette' }) }, null,
        { label: 'Reset panel sizes', run: () => void api.updateSettings({ ...get().settings, explorerWidth: 270, editorRatio: 0.45 }).then((settings) => set({ settings }), showError) },
        { label: 'Keyboard shortcuts', run: () => openPanel('shortcuts') }, { label: 'Settings…', run: () => openPanel('settings') }])}>View</button>
      <span className="w-px h-5 bg-line mx-1" />
      <button className="tool" title="New SQL tab (Ctrl+N)" onClick={() => void newSql()}><FilePlus2 size={15} />New SQL</button>
      <button className="tool" title="Open SQL file (Ctrl+O)" onClick={() => openFile()}><FolderOpen size={15} />Open</button>
      <button className="tool" title="Save (Ctrl+S)" disabled={!sql} onClick={() => void save(tab!.id)}><Save size={15} />Save</button>
      <span className="flex-1" />
      <button className="tool" onClick={() => openPanel('history')}><History size={15} />History</button>
      <button className="tool px-1.5" aria-label="Settings" title="Settings" onClick={() => openPanel('settings')}><Gear size={15} /></button>
    </header>
  )
}

function TabBar() {
  const tabs = useApp((s) => s.tabs)
  const active = useApp((s) => s.active)
  const profiles = useApp((s) => s.profiles)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => { ref.current?.querySelector('[aria-selected=true]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }) }, [active])
  const closeMany = async (list: Tab[]) => { for (const t of list) if (!(await closeTab(t.id))) return }
  return (
    <div className="flex items-stretch bg-bg border-b border-line shrink-0 h-8">
      <div ref={ref} role="tablist" aria-label="Open tabs" className="flex overflow-x-auto min-w-0" style={{ scrollbarWidth: 'none' }}>
        {tabs.map((t) => {
          const p = profiles.find((x) => x.id === t.profileId)
          return (
            <div key={t.id} role="tab" tabIndex={0} aria-selected={t.id === active} className="tab" title={t.type === 'sql' && t.file ? t.file.path : p ? `${p.name}` : undefined}
              onMouseDown={(e) => { if (e.button === 0) set({ active: t.id }); if (e.button === 1) { e.preventDefault(); void closeTab(t.id) } }} onDoubleClick={() => renameTab(t.id)}
              onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') set({ active: t.id }) }}
              onContextMenu={(e) => { e.preventDefault(); showMenu(e.clientX, e.clientY, [
                { label: 'Rename…', disabled: t.type !== 'sql' || !!t.file, why: 'Only unsaved SQL tabs can be renamed', run: () => renameTab(t.id) }, null, { label: 'Close', hint: keysOf('close-tab'), run: () => void closeTab(t.id) },
                { label: 'Close others', disabled: tabs.length < 2, run: () => void closeMany(tabs.filter((x) => x.id !== t.id)) }, { label: 'Close all', run: () => void closeMany(tabs) }]) }}>
              {t.type === 'table' && <Table2 size={13} aria-hidden />}
              {p?.color && <span className="w-2 h-2 rounded-full" style={{ background: p.color }} />}
              <span className="max-w-52 truncate">{t.title}</span>
              {isBusy(t.job) && <span className="w-1.5 h-1.5 rounded-full bg-accent" title="Running" />}
              <button className="grid place-items-center w-4 h-4 rounded hover:bg-hover" tabIndex={-1} aria-label={`Close ${t.title}`} onMouseDown={(e) => e.stopPropagation()} onClick={(e) => { e.stopPropagation(); void closeTab(t.id) }}>
                {t.type === 'sql' && t.dirty ? <Circle size={8} fill="currentColor" role="img" aria-label="Unsaved" /> : <X size={12} />}</button>
            </div>
          )
        })}
      </div>
      <button className="tool h-8 px-2 rounded-none" aria-label="New SQL tab" title="New SQL tab (Ctrl+N)" onClick={() => void newSql()}><Plus size={14} /></button>
    </div>
  )
}

/** Always shows which server the next statement reaches. */
function ContextBar() {
  const tab = useApp(activeTab)
  const p = useApp((s) => s.profiles.find((x) => x.id === tab?.profileId))
  const c = useApp((s) => (tab ? s.conns[tab.profileId] : undefined))
  if (!tab || !p) return null
  const prod = p.environment === 'production'
  const writable = c?.status === 'connected' && !c.readOnly
  return (
    <div className={`flex items-center gap-2 h-7 px-3 border-b shrink-0 ${prod ? 'border-danger' : 'border-line'}`} style={prod ? { background: 'color-mix(in srgb, var(--danger) 12%, var(--panel))' } : undefined} aria-label="Active connection" role="region">
      <span className={`badge ${prod ? 'border-danger text-danger' : p.environment === 'staging' ? 'border-warn text-warn' : 'border-line text-muted'}`}>{envLabel(p)}</span>
      <span className="truncate font-semibold">{p.name}</span><span className="truncate text-muted select-text">{p.user}@{p.host}:{p.port}{(tab.type === 'sql' ? tab.database : tab.ref.database) && ` / ${tab.type === 'sql' ? tab.database : tab.ref.database}`}</span>
      <span className="flex-1" />
      {c?.status === 'connected' && p.readOnly && (writable
        ? <button className="tool h-6 text-danger" title={`Until ${new Date(c.unlockedUntil).toLocaleTimeString()}`} onClick={() => lockWrites(p.id)}><LockOpen size={13} />Writes unlocked. Lock</button>
        : <button className="tool h-6" onClick={() => void unlockWrites(p.id)}><Lock size={13} />Read-only. Unlock…</button>)}
    </div>
  )
}

function StatusBar() {
  const tab = useApp(activeTab)
  const c = useApp((s) => (tab ? s.conns[tab.profileId] : undefined))
  const transfers = useApp((s) => s.transfers)
  const job = tab?.job
  const rows = job?.results.reduce((n, r) => n + r.rowCount, 0) ?? 0
  return (
    <footer className="flex items-center gap-4 h-6 px-3 border-t border-line bg-panel text-muted text-xs shrink-0 whitespace-nowrap overflow-hidden">
      <span>{!tab ? 'Ready' : !tab.profileId ? 'No connection' : c?.status === 'connected' ? `${c.info?.product} ${c.info?.version}, ${c.info?.encrypted ? 'encrypted' : 'not encrypted'}` : (c?.status ?? 'disconnected')}</span>
      {job && <span role="status">{isFinal(job) ? { completed: 'Completed', failed: 'Failed', cancelled: 'Cancelled', 'unknown-outcome': 'Outcome unknown' }[job.state as 'completed'] : 'Running'}, <Elapsed job={job} />{job.results.length > 0 && `, ${rowsText(rows)} loaded`}</span>}
      <span className="flex-1" />
      {transfers.filter((t) => t.state === 'running').map((t) => <span key={t.id} className="flex items-center gap-2">{progress(t)}<button className="underline" onClick={() => void api.cancelTransfer(t.id).catch(showError)}>Cancel</button></span>)}
      {tab?.type === 'sql' && tab.file && <span>{tab.file.encoding.toUpperCase()}, {tab.file.eol.toUpperCase()}</span>}
    </footer>
  )
}

function Welcome() {
  const none = useApp((s) => s.profiles.length === 0)
  return (
    <div className="h-full grid place-items-center"><div className="flex flex-col items-center gap-4 text-center">
      <h1 className="text-lg font-semibold">{none ? 'Add a connection to begin' : 'Open a table or write a query'}</h1>
      <p className="text-muted max-w-sm">{none ? 'DBNyawit works with MySQL, MariaDB and SQL Server. You can also edit SQL files without a connection.' : 'Double-click a connection in the explorer to connect, then open a table.'}</p>
      <div className="flex gap-2">{none && <button className="btn btn-primary" onClick={() => set({ editing: {} })}>New connection</button>}<button className="btn" onClick={() => void newSql()}>New SQL tab</button><button className="btn" onClick={() => openFile()}>Open SQL file</button></div>
    </div></div>
  )
}

export function App() {
  const ready = useApp((s) => s.ready)
  const [failed, setFailed] = useState('')
  const width = useApp((s) => s.settings.explorerWidth)
  const tabs = useApp((s) => s.tabs)
  const active = useApp((s) => s.active)
  const editing = useApp((s) => s.editing)
  const designing = useApp((s) => s.designing)
  useTheme()
  useEffect(() => { start().catch((e) => setFailed(e.message)) }, [])
  useEffect(() => {
    const key = (e: KeyboardEvent) => { if (handleKey(e)) { e.preventDefault(); e.stopPropagation() } }
    // The webview's own menu offers Reload, which would drop open work.
    const menu = (e: MouseEvent) => { if (!(e.target as HTMLElement).closest('input,textarea,.cm-content,.select-text')) e.preventDefault() }
    const focus = () => { const t = activeTab(get()); if (t && mayCheck(t.id)) void checkExternalChange(t.id) }
    addEventListener('keydown', key, true)
    addEventListener('contextmenu', menu)
    addEventListener('focus', focus)
    const timer = setInterval(() => void persistTabs().catch(() => {}), 15000)
    return () => { removeEventListener('keydown', key, true); removeEventListener('contextmenu', menu); removeEventListener('focus', focus); clearInterval(timer) }
  }, [])
  const saveLayout = () => void api.updateSettings(get().settings).catch(() => {})
  const setWidth = (f: (w: number) => number) => set((s) => ({ settings: { ...s.settings, explorerWidth: Math.max(180, Math.min(600, f(s.settings.explorerWidth))) } }))
  if (failed) return <div className="p-8 select-text"><h1 className="text-lg font-semibold mb-2">DBNyawit could not start</h1><p className="text-danger">{failed}</p></div>
  if (!ready) return null
  return (
    <div className="flex flex-col h-full">
      <MenuBar />
      <div className="flex flex-1 min-h-0">
        <aside style={{ width }} className="shrink-0 min-h-0"><Boundary name="The explorer"><Explorer /></Boundary></aside>
        <Splitter axis="x" label="Resize explorer" onDrag={(d) => setWidth((w) => w + d)} onEnd={saveLayout} onReset={() => { setWidth(() => 270); saveLayout() }} />
        <main className="flex flex-col flex-1 min-w-0 bg-panel">
          {tabs.length > 0 && <TabBar />}
          <ContextBar />
          <div className="flex-1 min-h-0">{tabs.length === 0 ? <Welcome /> : tabs.map((t) => <Boundary key={t.id} name={t.title}>{t.type === 'sql' ? <SqlTabView tab={t} active={t.id === active} /> : <TableTabView tab={t} active={t.id === active} />}</Boundary>)}</div>
        </main>
      </div>
      <StatusBar />
      {designing && <Boundary name="The designer" onClose={() => set({ designing: null })}><DesignDialog d={designing} /></Boundary>}
      {editing && <Boundary key={editing.id ?? 'new'} name="The connection dialog" onClose={() => set({ editing: null })}><ConnectionDialog initial={editing} /></Boundary>}
      <Tools /><Panels /><MenuHost /><DialogHost /><Toasts />
    </div>
  )
}
