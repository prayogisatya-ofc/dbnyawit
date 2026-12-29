import { useEffect, useMemo, useRef, useState } from 'react'
import { api, type Mark, type SavedQuery } from '../../bindings/api'
import { checkUpdate, closeTab, composeQuery, connect, disconnect, explain, exportProfiles, format, importProfiles, keepQuery, newSql, openFile, openMark, openRecent, sameMark, run, runFile, save } from '../../app/actions'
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
      ...(sql ? [{ label: 'Jalankan perintah', hint: keysOf('run'), run: () => void run(sql.id, false) }, { label: 'Jalankan skrip', hint: keysOf('run-script'), run: () => void run(sql.id, true) }, { label: 'Rapikan SQL', hint: keysOf('format'), run: () => format(sql.id) },
        { label: 'Lihat perkiraan plan', hint: keysOf('plan'), run: () => explain(sql.id) }, { label: 'Simpan', hint: keysOf('save'), run: () => void save(sql.id) }, { label: 'Simpan query…', run: () => keepQuery(sql.id) }] : []),
      { label: 'Tab SQL baru', hint: keysOf('new-tab'), run: () => void newSql() }, { label: 'Buka file SQL…', hint: keysOf('open'), run: () => openFile() }, { label: 'Jalankan file SQL…', run: () => runFile() }, { label: 'Rakit query…', run: () => composeQuery() },
      { label: 'Koneksi baru…', run: () => set({ editing: {} }) }, { label: 'Query tersimpan…', run: () => openTool({ kind: 'saved' }) }, { label: 'Riwayat query…', run: () => openPanel('history') }, { label: 'Pengaturan…', run: () => openPanel('settings') },
      { label: 'Cek pembaruan…', run: () => checkUpdate() }, { label: 'Panduan', run: () => openTool({ kind: 'guide' }) }, { label: 'Pintasan keyboard', run: () => openPanel('shortcuts') }, { label: 'Export koneksi…', run: () => exportProfiles() }, { label: 'Import koneksi…', run: () => importProfiles() },
      ...(t ? [{ label: 'Tutup tab', hint: keysOf('close-tab'), run: () => void closeTab(t.id) }] : []),
      ...tabs.filter((x) => x.id !== t?.id).map((x) => ({ label: `Ke ${x.title}`, hint: 'Tab', run: () => set({ active: x.id }) })),
      ...profiles.flatMap((p) => (connected(get(), p.id) ? [{ label: `Sesi server ${p.name}…`, run: () => openTool({ kind: 'sessions', profileId: p.id }) }, { label: `Putuskan ${p.name}`, run: () => void disconnect(p.id).catch(showError) }] : [{ label: `Sambungkan ${p.name}`, run: () => void connect(p.id) }])),
      ...saved.map((s) => ({ label: `Buka query ${s.title}`, hint: 'Tersimpan', run: () => void newSql({ text: s.sql, title: s.title }) })),
      ...recent.map((r) => ({ label: `Buka ${r.path}`, hint: 'Terakhir', run: () => openRecent(r.path) })),
    ]
  }, [tabs, profiles, recent, saved])
  const object = (m: Mark, hint: string): Item[] => {
    const p = profiles.find((x) => x.id === m.profileId)
    return p ? [{ label: `${m.ref.name}  (${[p.name, m.ref.database, m.ref.schema].filter(Boolean).join(' / ')})`, hint, run: () => void openMark(m).catch(showError) }] : []
  }
  const words = q.toLowerCase().split(/\s+/).filter(Boolean)
  const known = [...items, ...marks.favorites.flatMap((m) => object(m, 'Favorit')), ...marks.recentObjects.filter((m) => !marks.favorites.some((f) => sameMark(f, m))).flatMap((m) => object(m, 'Terakhir'))]
    .filter((x) => words.every((w) => x.label.toLowerCase().includes(w)))
  const shown = [...known, ...found.flatMap((m) => object(m, m.ref.kind)).filter((x) => !known.some((k) => k.label === x.label))].slice(0, 100)
  const at = Math.min(i, shown.length - 1)
  const go = (x?: Item) => { if (x) { openTool(null); x.run() } }
  useEffect(() => { list.current?.children[at]?.scrollIntoView({ block: 'nearest' }) }, [at])
  return (
    <Modal title="Perintah" width={560} onClose={() => openTool(null)}>
      <input className="field mb-2" data-autofocus role="combobox" aria-expanded aria-controls="palette" aria-activedescendant={`palette-${at}`} aria-label="Cari perintah" placeholder="Cari perintah, tab, tabel, koneksi, dan query tersimpan" value={q} onChange={(e) => { setQ(e.target.value); setI(0) }}
        onKeyDown={(e) => { if (e.key === 'ArrowDown') setI(Math.min(at + 1, shown.length - 1)); else if (e.key === 'ArrowUp') setI(Math.max(at - 1, 0)); else if (e.key === 'Enter') go(shown[at]); else return; e.preventDefault() }} />
      <div ref={list} id="palette" role="listbox" aria-label="Perintah" className="h-80 overflow-auto">
        {shown.map((x, k) => <div key={x.label + k} id={`palette-${k}`} role="option" aria-selected={k === at} className={`flex items-center h-7 px-2 rounded ${k === at ? 'bg-selected' : ''}`} onMouseMove={() => { if (k !== at) setI(k) }} onClick={() => go(x)}><span className="flex-1 truncate">{x.label}</span><span className="text-muted text-xs">{x.hint}</span></div>)}
        {!shown.length && <p className="p-2 text-muted">Tidak ada yang cocok.</p>}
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
    const a = await ask({ title: 'Hapus query tersimpan ini?', body: x.title, choices: [CANCEL, { id: 'go', label: 'Hapus query', kind: 'danger' }] })
    if (a.id === 'go') { await api.deleteQuery(x.id); load() }
  }
  return (
    <Modal title="Query tersimpan" width={700} onClose={() => openTool(null)} footer={<button className="btn btn-primary" onClick={() => openTool(null)}>Tutup</button>}>
      <input className="field mb-3" data-autofocus aria-label="Cari query tersimpan" placeholder="Cari judul dan isi SQL" value={q} onChange={(e) => setQ(e.target.value)} />
      <div className="h-80 overflow-auto border border-line rounded">
        {list?.length === 0 && <p className="p-3 text-muted">Belum ada query tersimpan. Di tab SQL, pilih Query, lalu Simpan query.</p>}
        {list?.filter((x) => `${x.title} ${x.sql}`.toLowerCase().includes(q.toLowerCase())).map((x) => (
          <div key={x.id} className="flex items-center gap-2 px-3 py-1.5 border-b border-line"><div className="flex-1 min-w-0"><p className="truncate">{x.title}</p><p className="font-mono text-xs text-muted truncate" title={x.sql}>{x.sql}</p></div>
            <button className="tool" onClick={() => { openTool(null); newSql({ text: x.sql, title: x.title }) }}>Buka</button><button className="tool text-danger" onClick={() => void drop(x).catch(showError)}>Hapus</button></div>))}
      </div>
    </Modal>
  )
}
