import { useEffect, useState } from 'react'
import { api, type Scan } from '../../bindings/api'
import { cancelTransfer, connect, unlockWrites } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { connected, envLabel, errorText, set, useApp } from '../../stores/app'
import { openTool, showError, toast } from '../../stores/ui'
import { bytes } from '../results/cells'
import { Problems } from './Report'
import { progress, units } from './outcome'

const ENC = [['', 'Deteksi UTF-8 atau UTF-16'], ['windows-1252', 'Windows-1252'], ['iso-8859-1', 'ISO-8859-1']]

/** Checks a SQL file of any size, shows what it contains and runs it. */
export function ScriptDialog({ path, ...first }: { path: string; profileId: string; database: string }) {
  const profiles = useApp((s) => s.profiles)
  const [profileId, setProfile] = useState(first.profileId)
  const [database, setDatabase] = useState(first.database)
  const [encoding, setEncoding] = useState('')
  const [cont, setCont] = useState(false)
  const [head, setHead] = useState<{ name: string; size: number; encoding: string; text: string } | null>(null)
  const [error, setError] = useState('')
  const [dbs, setDbs] = useState<string[]>([])
  const [task, setTask] = useState('')
  const [scan, setScan] = useState<Scan | null>(null)
  const live = useApp((s) => connected(s, profileId))
  const locked = useApp((s) => s.conns[profileId]?.readOnly)
  const running = useApp((s) => s.transfers.find((t) => t.id === task))
  const profile = profiles.find((p) => p.id === profileId)

  useEffect(() => { api.previewSqlFile(path, encoding).then((h) => { setHead(h); setError('') }, (e) => { setHead(null); setError(errorText(e)) }) }, [path, encoding])
  useEffect(() => { setDbs([]); if (live) api.databases(profileId, false).then((l) => setDbs(l.items), () => {}) }, [live, profileId])
  // Any other choice needs a new check.
  useEffect(() => { setScan(null); setTask('') }, [profileId, database, encoding, cont, locked])
  useEffect(() => {
    if (!running || running.state === 'running') return
    setTask('')
    if (running.scan) setScan(running.scan)
    if (running.error) setError(errorText(running.error))
  }, [running])

  const x = { path, encoding, database, continue: cont }
  const check = async () => {
    setError('')
    if (!live && !(await connect(profileId))) return
    try {
      const t = await api.scanScript(profileId, x)
      set((s) => (s.transfers.some((k) => k.id === t.id) ? s : { transfers: [...s.transfers, t] }))
      setTask(t.id)
    } catch (e) { showError(e) }
  }
  const go = async () => {
    try {
      const t = await api.runScript(profileId, x, scan!.token)
      set((s) => (s.transfers.some((k) => k.id === t.id) ? s : { transfers: [...s.transfers, t] }))
      openTool(null)
      toast('info', 'File lagi dijalankan. Progresnya ada di bar bawah.')
    } catch (e) { setScan(null); showError(e) }
  }
  const prod = profile?.environment === 'production'
  const risky = !!scan && (scan.danger > 0 || scan.unknown > 0 || (prod && scan.writes > 0))
  return (
    <Modal title="Jalankan file SQL" width={760} onClose={() => { if (task) cancelTransfer(task); openTool(null) }} footer={<>
      <button className="btn" onClick={() => { if (task) cancelTransfer(task); openTool(null) }}>Batal</button>
      {scan ? <button className={`btn ${risky ? 'btn-danger' : 'btn-primary'}`} onClick={() => void go()}>Jalankan {units(scan.units, profileId)}</button>
        : <button className="btn btn-primary" disabled={!profileId || !head || !!task} onClick={() => void check()}>Cek file</button>}</>}>
      <div className="flex flex-col gap-3">
        <p className="select-text break-all">{path}{head && <span className="text-muted"> ({bytes(head.size)}, {(head.encoding || '').toUpperCase()})</span>}</p>
        <div className="grid grid-cols-3 gap-3">
          <label className="flex flex-col gap-1"><span className="label">Koneksi</span><select className="field" value={profileId} onChange={(e) => { setProfile(e.target.value); setDatabase('') }}><option value="" />{profiles.map((p) => <option key={p.id} value={p.id}>{p.name} ({envLabel(p)})</option>)}</select></label>
          <label className="flex flex-col gap-1"><span className="label">Database</span><input className="field" list="script-dbs" value={database} placeholder="(default server)" onChange={(e) => setDatabase(e.target.value)} /><datalist id="script-dbs">{dbs.map((d) => <option key={d} value={d} />)}</datalist></label>
          <label className="flex flex-col gap-1"><span className="label">Encoding</span><select className="field" value={encoding} onChange={(e) => setEncoding(e.target.value)}>{ENC.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select></label>
        </div>
        <label className="flex items-center gap-2"><input type="checkbox" checked={cont} onChange={(e) => setCont(e.target.checked)} />Lanjut terus walau ada perintah yang gagal</label>
        {profile && prod && <p className="text-danger">{profile.name} itu koneksi production ({profile.host}:{profile.port}).</p>}
        {live && locked && <p className="text-warn">Koneksi ini hanya baca. <button className="underline" onClick={() => void unlockWrites(profileId)}>Buka kunci…</button></p>}
        {head && <><div className="label">{head.size > 65536 ? 'Awal file' : 'File'}</div><pre className="h-48 overflow-auto p-2 bg-bg border border-line rounded font-mono text-xs select-text">{head.text}</pre></>}
        {error && <p className="text-danger whitespace-pre-line select-text" role="alert">{error}</p>}
        {running?.state === 'running' && <p role="status">{progress(running)}</p>}
        {scan && <div role="status"><p>{units(scan.units, profileId)}: {scan.writes.toLocaleString('id-ID')} mengubah data atau struktur{scan.unknown > 0 && `, ${scan.unknown.toLocaleString('id-ID')} tidak bisa dikenali`}{scan.danger > 0 && `, ${scan.danger.toLocaleString('id-ID')} menghapus atau mengganti sesuatu`}. Belum ada yang dijalankan.</p>
          <Problems list={scan.reasons} word="Baris" />
          <p className="text-muted mt-2">Perintah dijalankan satu per satu. Perubahan yang sudah terjadi sebelum error atau sebelum kamu batalkan tidak dikembalikan.</p></div>}
      </div>
    </Modal>
  )
}
