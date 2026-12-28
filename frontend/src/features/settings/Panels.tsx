import { useEffect, useState } from 'react'
import { api, type HistoryEntry, type Settings } from '../../bindings/api'
import { copy, newSql } from '../../app/actions'
import { ACTIONS, combo, conflict, FIXED, keysOf, type Action } from '../../app/shortcuts'
import { Modal } from '../../components/Overlay'
import { set, useApp } from '../../stores/app'
import { ask, CANCEL, showError, useUi } from '../../stores/ui'
import { duration } from '../results/cells'

const close = () => useUi.setState({ panel: null })

function NumberField({ label, value, min, max, onSave }: { label: string; value: number; min: number; max: number; onSave: (n: number) => void }) {
  const [t, setT] = useState(String(value))
  useEffect(() => setT(String(value)), [value])
  const n = Number(t), ok = /^\d+$/.test(t) && n >= min && n <= max
  return (
    <label className="flex items-center gap-3"><span className="flex-1">{label}</span>
      {!ok && <span className="text-danger text-xs" role="alert">{min} to {max}</span>}
      <input className="field w-24 text-right" inputMode="numeric" value={t} aria-invalid={!ok} onChange={(e) => setT(e.target.value)} onBlur={() => (ok ? n !== value && onSave(n) : setT(String(value)))} onKeyDown={(e) => { if (e.key === 'Enter' && ok) onSave(n) }} /></label>
  )
}

function SettingsPanel() {
  const s = useApp((x) => x.settings)
  const version = useApp((x) => x.version)
  const save = (p: Partial<Settings>) => void api.updateSettings({ ...useApp.getState().settings, ...p }).then((settings) => set({ settings }), showError)
  const num = (k: 'fontSize' | 'editorFontSize' | 'tabSize' | 'pageSize' | 'rowCap' | 'historyDays', label: string, min: number, max: number) =>
    <NumberField label={label} value={s[k]} min={min} max={max} onSave={(n) => save({ [k]: n })} />
  const reset = async () => {
    const a = await ask({ title: 'Reset all settings?', body: 'Appearance, limits and layout return to their defaults. Connections and history stay.', choices: [CANCEL, { id: 'go', label: 'Reset settings', kind: 'danger' }] })
    if (a.id === 'go') set({ settings: await api.resetSettings() })
  }
  return (
    <Modal title="Settings" onClose={close} width={500} footer={<><button className="btn mr-auto" onClick={() => void reset().catch(showError)}>Reset settings…</button><button className="btn btn-primary" onClick={close}>Done</button></>}>
      <div className="flex flex-col gap-2.5">
        <h3 className="font-semibold">Appearance</h3>
        <label className="flex items-center gap-3"><span className="flex-1">Theme</span>
          <select className="field w-36" data-autofocus value={s.theme} onChange={(e) => save({ theme: e.target.value as Settings['theme'] })}><option value="system">Same as system</option><option value="light">Light</option><option value="dark">Dark</option></select></label>
        {num('fontSize', 'Interface font size', 10, 20)}
        {num('editorFontSize', 'Editor font size', 9, 28)}
        {num('tabSize', 'Spaces per indent', 1, 8)}
        <h3 className="font-semibold mt-3">Data</h3>
        {num('pageSize', 'Rows per table page', 10, 5000)}
        {num('rowCap', 'Maximum rows kept per query result', 10, 100000)}
        <h3 className="font-semibold mt-3">Privacy</h3>
        <label className="flex items-center gap-3"><span className="flex-1">Keep SQL text in history<span className="block text-muted text-xs">Off: only time, database, duration and outcome. SQL text may contain sensitive values and is stored unencrypted on this computer.</span></span><input type="checkbox" checked={s.historySql} onChange={(e) => save({ historySql: e.target.checked })} /></label>
        {num('historyDays', 'Days to keep history', 1, 365)}
        <label className="flex items-center gap-3"><span className="flex-1">Reopen SQL tabs at start<span className="block text-muted text-xs">Stores the text of unsaved tabs on this computer. Nothing connects or runs by itself.</span></span><input type="checkbox" checked={s.restoreTabs} onChange={(e) => save({ restoreTabs: e.target.checked })} /></label>
        <div className="flex items-center mt-3"><p className="text-muted flex-1">DBNyawit {version}</p><button className="btn" title="Version, system and connection types. No names, hosts or SQL." onClick={() => void api.diagnostics().then((t) => copy(t, 'Diagnostics'), showError)}>Copy diagnostics</button></div>
      </div>
    </Modal>
  )
}

function HistoryPanel() {
  const [list, setList] = useState<HistoryEntry[] | null>(null)
  const [q, setQ] = useState('')
  const keeps = useApp((s) => s.settings.historySql)
  const load = () => void api.history(500).then(setList, showError)
  useEffect(load, [])
  const clear = async () => {
    const a = await ask({ title: 'Clear history?', body: 'Every history entry is deleted from this computer.', choices: [CANCEL, { id: 'go', label: 'Clear history', kind: 'danger' }] })
    if (a.id === 'go') { await api.clearHistory(); load() }
  }
  const shown = list?.filter((h) => `${h.sql ?? ''} ${h.profileName} ${h.database}`.toLowerCase().includes(q.toLowerCase()))
  return (
    <Modal title="Query history" onClose={close} width={860} footer={<><button className="btn mr-auto" disabled={!list?.length} onClick={() => void clear().catch(showError)}>Clear history…</button><button className="btn btn-primary" onClick={close}>Close</button></>}>
      <input className="field mb-3" data-autofocus aria-label="Search history" placeholder="Search history" value={q} onChange={(e) => setQ(e.target.value)} />
      {!keeps && <p className="text-muted mb-3">SQL text is not recorded. You can turn it on in Settings.</p>}
      <div className="h-96 overflow-auto border border-line rounded">
        {shown?.length === 0 && <p className="p-3 text-muted">{list?.length ? 'Nothing matches.' : 'No queries yet.'}</p>}
        {shown?.map((h) => (
          <div key={h.id} className="flex items-center gap-3 px-3 py-1.5 border-b border-line">
            <div className="flex-1 min-w-0"><p className="font-mono text-xs truncate select-text" title={h.sql ?? undefined}>{h.sql ?? <span className="text-muted">(SQL text not recorded)</span>}</p>
              <p className="text-muted text-xs truncate">{new Date(h.startedAt).toLocaleString()}, {h.profileName}{h.database && ` / ${h.database}`}, {duration(h.durationMs)}, <span className={h.status === 'completed' ? '' : 'text-danger'}>{h.status}</span></p></div>
            {h.sql && <><button className="tool" onClick={() => copy(h.sql!, 'SQL')}>Copy</button><button className="tool" onClick={() => { newSql({ text: h.sql!, database: h.database, ...(useApp.getState().profiles.some((p) => p.id === h.profileId) ? { profileId: h.profileId } : {}) }); close() }}>Open</button></>}
          </div>
        ))}
      </div>
    </Modal>
  )
}

function ShortcutsPanel() {
  const custom = useApp((s) => s.settings.shortcuts)
  const [editing, setEditing] = useState<Action | null>(null)
  const [problem, setProblem] = useState('')
  const store = (shortcuts: Record<string, string>) => void api.updateSettings({ ...useApp.getState().settings, shortcuts }).then((settings) => set({ settings }), showError)
  return (
    <Modal title="Keyboard shortcuts" onClose={close} width={560} footer={<><button className="btn mr-auto" disabled={!Object.keys(custom).length} onClick={() => store({})}>Restore defaults</button><button className="btn btn-primary" data-autofocus onClick={close}>Close</button></>}>
      <p className="text-muted mb-3">Click the keys of an action, then press the new ones. Escape cancels.</p>
      <div className="grid grid-cols-[1fr_auto] gap-y-1 items-center">{(Object.keys(ACTIONS) as Action[]).map((a) => (
        <div key={a} className="contents"><span>{ACTIONS[a][0]}{editing === a && problem && <span className="block text-danger text-xs" role="alert">{problem}</span>}</span>
          <button className={`field w-48 text-left font-mono text-xs ${custom[a] ? 'text-accent' : ''}`} aria-label={`Keys for ${ACTIONS[a][0]}`} onClick={() => { setEditing(a); setProblem('') }} onBlur={() => setEditing((x) => (x === a ? null : x))}
            onKeyDown={(e) => {
              if (editing !== a) return
              e.preventDefault()
              e.stopPropagation()
              if (e.key === 'Escape') return setEditing(null)
              const keys = combo(e)
              if (!keys) return
              const why = conflict(a, keys, custom)
              if (why) return setProblem(why)
              const next = { ...custom, [a]: keys }
              if (keys === ACTIONS[a][1]) delete next[a]
              store(next)
              setEditing(null)
            }}>{editing === a ? 'Press the keys…' : keysOf(a, custom)}</button></div>))}
        {FIXED.map(([k, l]) => <div key={k} className="contents text-muted"><span>{l}</span><span className="font-mono text-xs px-2">{k}</span></div>)}</div>
    </Modal>
  )
}

export function Panels() {
  const panel = useUi((s) => s.panel)
  return panel === 'settings' ? <SettingsPanel /> : panel === 'history' ? <HistoryPanel /> : panel === 'shortcuts' ? <ShortcutsPanel /> : null
}
