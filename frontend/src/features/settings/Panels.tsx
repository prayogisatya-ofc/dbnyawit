import { JOB } from '../../app/words'
import { useEffect, useState } from 'react'
import { api, type HistoryEntry, type Settings } from '../../bindings/api'
import { changeSettings, copy, newSql } from '../../app/actions'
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
      {!ok && <span className="text-danger text-xs" role="alert">{min} sampai {max}</span>}
      <input className="field w-24 text-right" inputMode="numeric" value={t} aria-invalid={!ok} onChange={(e) => setT(e.target.value)} onBlur={() => (ok ? n !== value && onSave(n) : setT(String(value)))} onKeyDown={(e) => { if (e.key === 'Enter' && ok) onSave(n) }} /></label>
  )
}

function SettingsPanel() {
  const s = useApp((x) => x.settings)
  const version = useApp((x) => x.version)
  const save = (p: Partial<Settings>) => void changeSettings(p)
  const num = (k: 'fontSize' | 'editorFontSize' | 'tabSize' | 'pageSize' | 'rowCap' | 'historyDays', label: string, min: number, max: number) =>
    <NumberField label={label} value={s[k]} min={min} max={max} onSave={(n) => save({ [k]: n })} />
  const reset = async () => {
    const a = await ask({ title: 'Kembalikan semua pengaturan?', body: 'Tampilan, batas, dan tata letak kembali ke awal. Koneksi dan riwayat tetap ada.', choices: [CANCEL, { id: 'go', label: 'Kembalikan pengaturan', kind: 'danger' }] })
    if (a.id === 'go') set({ settings: await api.resetSettings() })
  }
  return (
    <Modal title="Pengaturan" onClose={close} width={500} footer={<><button className="btn mr-auto" onClick={() => void reset().catch(showError)}>Kembalikan ke awal…</button><button className="btn btn-primary" onClick={close}>Selesai</button></>}>
      <div className="flex flex-col gap-2.5">
        <h3 className="font-semibold">Tampilan</h3>
        <label className="flex items-center gap-3"><span className="flex-1">Tema</span>
          <select className="field w-36" data-autofocus value={s.theme} onChange={(e) => save({ theme: e.target.value as Settings['theme'] })}><option value="system">Ikut sistem</option><option value="light">Terang</option><option value="dark">Gelap</option></select></label>
        {num('fontSize', 'Ukuran font aplikasi', 10, 20)}
        {num('editorFontSize', 'Ukuran font editor', 9, 28)}
        {num('tabSize', 'Spasi per indentasi', 1, 8)}
        <h3 className="font-semibold mt-3">Data</h3>
        {num('pageSize', 'Baris per halaman tabel', 10, 5000)}
        {num('rowCap', 'Maksimal baris per hasil query', 10, 100000)}
        <h3 className="font-semibold mt-3">Privasi</h3>
        <label className="flex items-center gap-3"><span className="flex-1">Simpan teks SQL di riwayat<span className="block text-muted text-xs">Kalau mati, yang dicatat cuma waktu, database, durasi, dan hasil. Teks SQL bisa berisi data sensitif dan disimpan tanpa enkripsi di komputer ini.</span></span><input type="checkbox" checked={s.historySql} onChange={(e) => save({ historySql: e.target.checked })} /></label>
        {num('historyDays', 'Lama riwayat disimpan (hari)', 1, 365)}
        <label className="flex items-center gap-3"><span className="flex-1">Buka lagi tab SQL waktu aplikasi dibuka<span className="block text-muted text-xs">Teks tab yang belum disimpan ditaruh di komputer ini. Tidak ada yang menyambung atau jalan sendiri.</span></span><input type="checkbox" checked={s.restoreTabs} onChange={(e) => save({ restoreTabs: e.target.checked })} /></label>
        <div className="flex items-center mt-3"><p className="text-muted flex-1">DBNyawit {version}</p><button className="btn" title="Versi, sistem, dan jenis koneksi. Tanpa nama, host, atau SQL." onClick={() => void api.diagnostics().then((t) => copy(t, 'Info diagnostik'), showError)}>Salin info diagnostik</button></div>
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
    const a = await ask({ title: 'Hapus riwayat?', body: 'Semua catatan riwayat dihapus dari komputer ini.', choices: [CANCEL, { id: 'go', label: 'Hapus riwayat', kind: 'danger' }] })
    if (a.id === 'go') { await api.clearHistory(); load() }
  }
  const shown = list?.filter((h) => `${h.sql ?? ''} ${h.profileName} ${h.database}`.toLowerCase().includes(q.toLowerCase()))
  return (
    <Modal title="Riwayat query" onClose={close} width={860} footer={<><button className="btn mr-auto" disabled={!list?.length} onClick={() => void clear().catch(showError)}>Hapus riwayat…</button><button className="btn btn-primary" onClick={close}>Tutup</button></>}>
      <input className="field mb-3" data-autofocus aria-label="Cari di riwayat" placeholder="Cari di riwayat" value={q} onChange={(e) => setQ(e.target.value)} />
      {!keeps && <p className="text-muted mb-3">Teks SQL tidak dicatat. Bisa kamu nyalakan di Pengaturan.</p>}
      <div className="h-96 overflow-auto border border-line rounded">
        {shown?.length === 0 && <p className="p-3 text-muted">{list?.length ? 'Tidak ada yang cocok.' : 'Belum ada query.'}</p>}
        {shown?.map((h) => (
          <div key={h.id} className="flex items-center gap-3 px-3 py-1.5 border-b border-line">
            <div className="flex-1 min-w-0"><p className="font-mono text-xs truncate select-text" title={h.sql ?? undefined}>{h.sql ?? <span className="text-muted">(teks SQL tidak dicatat)</span>}</p>
              <p className="text-muted text-xs truncate">{new Date(h.startedAt).toLocaleString('id-ID')}, {h.profileName}{h.database && ` / ${h.database}`}, {duration(h.durationMs)}, <span className={h.status === 'completed' ? '' : 'text-danger'}>{JOB[h.status as keyof typeof JOB] ?? h.status}</span></p></div>
            {h.sql && <><button className="tool" onClick={() => copy(h.sql!, 'SQL')}>Salin</button><button className="tool" onClick={() => { newSql({ text: h.sql!, database: h.database, ...(useApp.getState().profiles.some((p) => p.id === h.profileId) ? { profileId: h.profileId } : {}) }); close() }}>Buka</button></>}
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
  const store = (shortcuts: Record<string, string>) => void changeSettings({ shortcuts })
  return (
    <Modal title="Pintasan keyboard" onClose={close} width={560} footer={<><button className="btn mr-auto" disabled={!Object.keys(custom).length} onClick={() => store({})}>Kembalikan ke awal</button><button className="btn btn-primary" data-autofocus onClick={close}>Tutup</button></>}>
      <p className="text-muted mb-3">Klik tombol di sebuah aksi, lalu tekan kombinasi yang baru. Escape buat batal.</p>
      <div className="grid grid-cols-[1fr_auto] gap-y-1 items-center">{(Object.keys(ACTIONS) as Action[]).map((a) => (
        <div key={a} className="contents"><span>{ACTIONS[a][0]}{editing === a && problem && <span className="block text-danger text-xs" role="alert">{problem}</span>}</span>
          <button className={`field w-48 text-left font-mono text-xs ${custom[a] ? 'text-accent' : ''}`} aria-label={`Tombol untuk ${ACTIONS[a][0]}`} onClick={() => { setEditing(a); setProblem('') }} onBlur={() => setEditing((x) => (x === a ? null : x))}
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
            }}>{editing === a ? 'Tekan tombolnya…' : keysOf(a, custom)}</button></div>))}
        {FIXED.map(([k, l]) => <div key={k} className="contents text-muted"><span>{l}</span><span className="font-mono text-xs px-2">{k}</span></div>)}</div>
    </Modal>
  )
}

export function Panels() {
  const panel = useUi((s) => s.panel)
  return panel === 'settings' ? <SettingsPanel /> : panel === 'history' ? <HistoryPanel /> : panel === 'shortcuts' ? <ShortcutsPanel /> : null
}
