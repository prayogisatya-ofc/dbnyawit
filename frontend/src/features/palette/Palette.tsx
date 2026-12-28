import { useEffect, useMemo, useRef, useState } from 'react'
import { api, type Mark, type SavedQuery } from '../../bindings/api'
import { closeTab, connect, disconnect, explain, exportProfiles, format, importProfiles, keepQuery, newSql, openFile, openMark, openRecent, sameMark, run, runFile, save } from '../../app/actions'
import { keysOf, openPanel } from '../../app/shortcuts'
import { Modal } from '../../components/Overlay'
import { activeTab, connected, get, set, useApp } from '../../stores/app'
import { ask, CANCEL, openTool, showError } from '../../stores/ui'

interface Item { label: string; hint?: string; run: () => void }

export function Palette() {
  const [q, setQ] = useState('')
  const [i, setI] = useState(0)
  const [found, setFound] = useState<Mark[]>([])
  const marks = useApp((s) => s.settings)
  const [saved, setSaved] = useState<SavedQuery[]>([])
  const tabs = useApp((s) => s.tabs), profiles = useApp((s) => s.profiles), recent = useApp((s) => s.recent)
  const text = q.trim()
  useEffect(() => {
    setFound([])
    if (text.length < 3) return
    let on = true
    const timer = setTimeout(() => {
      const s = get(), t = activeTab(s)
      for (const p of s.profiles.filter((x) => connected(s, x.id))) {
        const db = t?.profileId === p.id ? (t.type === 'sql' ? t.database : t.ref.database) : (s.conns[p.id]?.info?.database ?? '')
        // A search is a convenience: missing rights on one server must not hide the rest.
        api.findObjects(p.id, db, text).then((l) => { if (on) setFound((f) => [...f, ...l.map((ref) => ({ profileId: p.id, ref }))]) }, () => {})
      }
    }, 250)
    return () => { on = false; clearTimeout(timer) }
  }, [text])
  const list = useRef<HTMLDivElement>(null)
  useEffect(() => { api.savedQueries().then(setSaved, () => {}) }, [])
  const items = useMemo((): Item[] => {
    const t = activeTab(get()), sql = t?.type === 'sql' ? t : null
    return [
      ...(sql ? [{ label: 'Run statement', hint: keysOf('run'), run: () => void run(sql.id, false) }, { label: 'Run script', hint: keysOf('run-script'), run: () => void run(sql.id, true) }, { label: 'Format SQL', hint: keysOf('format'), run: () => format(sql.id) },
        { label: 'Show estimated plan', hint: keysOf('plan'), run: () => explain(sql.id) }, { label: 'Save', hint: keysOf('save'), run: () => void save(sql.id) }, { label: 'Save query…', run: () => keepQuery(sql.id) }] : []),
      { label: 'New SQL tab', hint: keysOf('new-tab'), run: () => void newSql() }, { label: 'Open SQL file…', hint: keysOf('open'), run: () => openFile() }, { label: 'Run SQL file…', run: () => runFile() },
      { label: 'New connection…', run: () => set({ editing: {} }) }, { label: 'Saved queries…', run: () => openTool({ kind: 'saved' }) }, { label: 'Query history…', run: () => openPanel('history') }, { label: 'Settings…', run: () => openPanel('settings') },
      { label: 'User guide', run: () => openTool({ kind: 'guide' }) }, { label: 'Keyboard shortcuts', run: () => openPanel('shortcuts') }, { label: 'Export connections…', run: () => exportProfiles() }, { label: 'Import connections…', run: () => importProfiles() },
      ...(t ? [{ label: 'Close tab', hint: keysOf('close-tab'), run: () => void closeTab(t.id) }] : []),
      ...tabs.filter((x) => x.id !== t?.id).map((x) => ({ label: `Go to ${x.title}`, hint: 'Tab', run: () => set({ active: x.id }) })),
      ...profiles.flatMap((p) => (connected(get(), p.id) ? [{ label: `Server sessions of ${p.name}…`, run: () => openTool({ kind: 'sessions', profileId: p.id }) }, { label: `Disconnect ${p.name}`, run: () => void disconnect(p.id).catch(showError) }] : [{ label: `Connect ${p.name}`, run: () => void connect(p.id) }])),
      ...saved.map((s) => ({ label: `Open query ${s.title}`, hint: 'Saved', run: () => void newSql({ text: s.sql, title: s.title }) })),
      ...recent.map((r) => ({ label: `Open ${r.path}`, hint: 'Recent', run: () => openRecent(r.path) })),
    ]
  }, [tabs, profiles, recent, saved])
  const object = (m: Mark, hint: string): Item[] => {
    const p = profiles.find((x) => x.id === m.profileId)
    return p ? [{ label: `${m.ref.name}  (${[p.name, m.ref.database, m.ref.schema].filter(Boolean).join(' / ')})`, hint, run: () => void openMark(m).catch(showError) }] : []
  }
  const words = q.toLowerCase().split(/\s+/).filter(Boolean)
  const known = [...items, ...marks.favorites.flatMap((m) => object(m, 'Favourite')), ...marks.recentObjects.filter((m) => !marks.favorites.some((f) => sameMark(f, m))).flatMap((m) => object(m, 'Recent'))]
    .filter((x) => words.every((w) => x.label.toLowerCase().includes(w)))
  const shown = [...known, ...found.flatMap((m) => object(m, m.ref.kind)).filter((x) => !known.some((k) => k.label === x.label))].slice(0, 100)
  const at = Math.min(i, shown.length - 1)
  const go = (x?: Item) => { if (x) { openTool(null); x.run() } }
  useEffect(() => { list.current?.children[at]?.scrollIntoView({ block: 'nearest' }) }, [at])
  return (
    <Modal title="Commands" width={560} onClose={() => openTool(null)}>
      <input className="field mb-2" data-autofocus role="combobox" aria-expanded aria-controls="palette" aria-activedescendant={`palette-${at}`} aria-label="Search commands" placeholder="Search commands, tabs, tables, connections and saved queries" value={q} onChange={(e) => { setQ(e.target.value); setI(0) }}
        onKeyDown={(e) => { if (e.key === 'ArrowDown') setI(Math.min(at + 1, shown.length - 1)); else if (e.key === 'ArrowUp') setI(Math.max(at - 1, 0)); else if (e.key === 'Enter') go(shown[at]); else return; e.preventDefault() }} />
      <div ref={list} id="palette" role="listbox" aria-label="Commands" className="h-80 overflow-auto">
        {shown.map((x, k) => <div key={x.label + k} id={`palette-${k}`} role="option" aria-selected={k === at} className={`flex items-center h-7 px-2 rounded ${k === at ? 'bg-selected' : ''}`} onMouseMove={() => { if (k !== at) setI(k) }} onClick={() => go(x)}><span className="flex-1 truncate">{x.label}</span><span className="text-muted text-xs">{x.hint}</span></div>)}
        {!shown.length && <p className="p-2 text-muted">Nothing matches.</p>}
      </div>
    </Modal>
  )
}

export function Saved() {
  const [list, setList] = useState<SavedQuery[] | null>(null)
  const [q, setQ] = useState('')
  const load = () => void api.savedQueries().then(setList, showError)
  useEffect(load, [])
  const drop = async (x: SavedQuery) => {
    const a = await ask({ title: 'Delete the saved query?', body: x.title, choices: [CANCEL, { id: 'go', label: 'Delete query', kind: 'danger' }] })
    if (a.id === 'go') { await api.deleteQuery(x.id); load() }
  }
  return (
    <Modal title="Saved queries" width={700} onClose={() => openTool(null)} footer={<button className="btn btn-primary" onClick={() => openTool(null)}>Close</button>}>
      <input className="field mb-3" data-autofocus aria-label="Search saved queries" placeholder="Search titles and SQL" value={q} onChange={(e) => setQ(e.target.value)} />
      <div className="h-80 overflow-auto border border-line rounded">
        {list?.length === 0 && <p className="p-3 text-muted">No saved queries yet. In a SQL tab, choose Query, Save query.</p>}
        {list?.filter((x) => `${x.title} ${x.sql}`.toLowerCase().includes(q.toLowerCase())).map((x) => (
          <div key={x.id} className="flex items-center gap-2 px-3 py-1.5 border-b border-line"><div className="flex-1 min-w-0"><p className="truncate">{x.title}</p><p className="font-mono text-xs text-muted truncate" title={x.sql}>{x.sql}</p></div>
            <button className="tool" onClick={() => { openTool(null); newSql({ text: x.sql, title: x.title }) }}>Open</button><button className="tool text-danger" onClick={() => void drop(x).catch(showError)}>Delete</button></div>))}
      </div>
    </Modal>
  )
}
