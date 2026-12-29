import { useEffect, useMemo, useRef, useState } from 'react'
import { api, type ImportPreview, type ImportSource, type ObjectRef, type Structure, type Transfer } from '../../bindings/api'
import { cancelTransfer } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { errorText, set, useApp } from '../../stores/app'
import { ask, CANCEL, openTool, showError } from '../../stores/ui'
import { cellText } from '../results/cells'
import { Problems } from './Report'
import { progress, summary } from './outcome'

const ENC = [['', 'Deteksi UTF-8 atau UTF-16'], ['windows-1252', 'Windows-1252'], ['iso-8859-1', 'ISO-8859-1']]

export function ImportDialog({ profileId, target, path }: { profileId: string; target: ObjectRef; path: string }) {
  const profile = useApp((s) => s.profiles.find((p) => p.id === profileId))
  const [src, setSrc] = useState<ImportSource>({ format: '', delimiter: /\.tsv$/i.test(path) ? 'tab' : ',', encoding: '', header: true, null: '', unguard: false, sheet: '' })
  const [st, setSt] = useState<Structure | null>(null)
  const [pre, setPre] = useState<ImportPreview | null>(null)
  const [error, setError] = useState('')
  const [map, setMap] = useState<Record<string, number>>({}) // column to position in the file
  const [mode, setMode] = useState<'stop' | 'atomic' | 'skip'>('atomic')
  const [batch, setBatch] = useState('500')
  const [check, setCheck] = useState('')
  const [result, setResult] = useState<Transfer | null>(null)
  const checking = useApp((s) => s.transfers.find((t) => t.id === check))
  const auto = useRef(true)

  useEffect(() => { api.structure(profileId, target, true).then(setSt, (e) => setError(errorText(e))) }, [profileId, target])
  useEffect(() => {
    let on = true
    api.previewImport(path, src).then((p) => { if (on) { setPre(p); setError('') } }, (e) => { if (on) { setPre(null); setError(errorText(e)) } })
    setResult(null)
    return () => { on = false }
  }, [path, src])
  const columns = useMemo(() => st?.columns.filter((c) => !c.locked || c.identity) ?? [], [st])
  const names = pre?.columns.join('\n')
  useEffect(() => {
    if (!names || !auto.current) return
    const file = names.split('\n').map((x) => x.toLowerCase())
    setMap(Object.fromEntries(columns.flatMap((c, i) => {
      const k = src.header || pre?.format === 'json' ? file.indexOf(c.name.toLowerCase()) : i < file.length ? i : -1
      return k >= 0 ? [[c.name, k]] : []
    })))
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the format follows from the names
  }, [names, columns, src.header])
  useEffect(() => { if (checking && checking.state !== 'running') { setResult(checking); setCheck('') } }, [checking])

  const edit = (x: Partial<ImportSource>) => setSrc((s) => ({ ...s, ...x }))
  const mapping = columns.flatMap((c) => (map[c.name] === undefined ? [] : [{ source: map[c.name]!, column: c.name }]))
  const missing = columns.filter((c) => map[c.name] === undefined && !c.nullable && c.default === null && !c.identity)
  const size = Number(batch), sizeOk = /^\d+$/.test(batch) && size >= 1 && size <= 10000
  const ready = !!pre && !!st && mapping.length > 0 && missing.length === 0 && sizeOk
  const start = async (dry: boolean) => {
    const o = { source: { ...src, format: pre!.format }, mapping, batch: size, skip: mode === 'skip', atomic: mode === 'atomic', check: dry }
    try {
      if (!dry && profile?.environment === 'production') {
        const a = await ask({ title: 'Import ke database production?', severity: 'danger', body: `Tujuan: ${profile.name} (${profile.host}:${profile.port}), ${target.database}, tabel ${target.name}`, choices: [CANCEL, { id: 'go', label: 'Import', kind: 'danger' }] })
        if (a.id !== 'go') return
      }
      setResult(null)
      const t = await api.importData(profileId, target, path, o)
      set((s) => (s.transfers.some((x) => x.id === t.id) ? s : { transfers: [...s.transfers, t] }))
      if (dry) setCheck(t.id)
      else openTool(null)
    } catch (e) {
      showError(e)
    }
  }
  const csv = pre?.format === 'csv' || (!pre && !/\.(json|ndjson|jsonl|xlsx)$/i.test(path))
  const box = (k: 'header' | 'unguard', label: string) => <label className="flex items-center gap-2"><input type="checkbox" checked={src[k]} onChange={(e) => edit({ [k]: e.target.checked })} />{label}</label>
  return (
    <Modal title={`Import ke ${target.name}`} width={900} onClose={() => openTool(null)} footer={<>
      <button className="btn mr-auto" disabled={!ready || !!check} onClick={() => void start(true)}>Cek saja</button>
      <button className="btn" onClick={() => openTool(null)}>Batal</button><button className="btn btn-primary" disabled={!ready || !!check} onClick={() => void start(false)}>Import</button></>}>
      <div className="flex flex-col gap-4">
        <p className="text-muted select-text break-all">{path}</p>
        <div className="flex flex-wrap items-end gap-3">
          {csv && <><label className="flex flex-col gap-1"><span className="label">Pemisah</span><select className="field w-32" value={src.delimiter} onChange={(e) => edit({ delimiter: e.target.value })}><option value=",">Koma</option><option value=";">Titik koma</option><option value="tab">Tab</option><option value="|">Garis tegak (|)</option></select></label>
            <label className="flex flex-col gap-1"><span className="label">Encoding</span><select className="field w-48" value={src.encoding} onChange={(e) => edit({ encoding: e.target.value })}>{ENC.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select></label></>}
          {pre?.format === 'xlsx' && <label className="flex flex-col gap-1"><span className="label">Sheet</span><select className="field w-48" value={src.sheet || pre.sheets[0]} onChange={(e) => edit({ sheet: e.target.value })}>{pre.sheets.map((s) => <option key={s}>{s}</option>)}</select></label>}
          {pre?.format !== 'json' && <label className="flex flex-col gap-1"><span className="label">Teks yang berarti NULL</span><input className="field w-40" value={src.null} placeholder="(kosong)" onChange={(e) => edit({ null: e.target.value })} /></label>}
          {pre?.format !== 'json' && box('header', 'Baris pertama berisi nama kolom')}
          {csv && box('unguard', "Buang ' di depan = + - @")}
        </div>
        {error && <p className="text-danger select-text" role="alert">{error}</p>}
        {pre && <div className="overflow-auto max-h-44 border border-line rounded"><table aria-label="Pratinjau file" className="font-mono text-xs">
          <thead><tr>{pre.columns.map((c, i) => <th key={i} className="text-left px-2 py-1 border-b border-r border-line bg-bg whitespace-nowrap">{c}</th>)}</tr></thead>
          <tbody>{pre.rows.map((r, i) => <tr key={i}>{r.map((c, k) => <td key={k} className={`px-2 py-0.5 border-b border-r border-line whitespace-nowrap max-w-64 truncate ${c === null ? 'text-muted italic' : ''}`}>{c === null ? 'NULL' : cellText(c)}</td>)}</tr>)}</tbody></table></div>}
        {pre?.problem && <p className="text-warn">{pre.problem}</p>}
        {st && pre && <div><h3 className="font-semibold mb-2">Kolom</h3>
          <div className="grid grid-cols-2 gap-x-6 gap-y-1.5 max-h-56 overflow-auto pr-1">{columns.map((c) => (
            <label key={c.name} className="flex items-center gap-2"><span className="flex-1 truncate" title={c.type}>{c.name} <span className="text-muted text-xs">{c.type}</span></span>
              <select className="field w-44" aria-invalid={missing.includes(c)} value={map[c.name] ?? ''} onChange={(e) => { auto.current = false; setMap((m) => { const n = { ...m }; if (e.target.value === '') delete n[c.name]; else n[c.name] = Number(e.target.value); return n }) }}>
                <option value="">{c.identity ? '(dinomori server)' : c.default !== null ? '(default)' : c.nullable ? '(NULL)' : '(pilih)'}</option>{pre.columns.map((n, i) => <option key={i} value={i}>{n}</option>)}</select></label>))}</div>
          {missing.length > 0 && <p className="text-danger mt-2">Kolom ini wajib diisi: {missing.map((c) => c.name).join(', ')}</p>}</div>}
        <div className="flex items-end gap-3">
          <label className="flex flex-col gap-1 flex-1"><span className="label">Kalau ada baris yang gagal</span><select className="field" value={mode} onChange={(e) => setMode(e.target.value as typeof mode)}>
            <option value="atomic">Batalkan semua (satu transaksi untuk seluruh file)</option><option value="stop">Stop, baris sebelumnya tetap masuk</option><option value="skip">Lewati, lalu lanjut</option></select></label>
          <label className="flex flex-col gap-1"><span className="label">Baris per batch</span><input className="field w-28" inputMode="numeric" aria-invalid={!sizeOk} value={batch} onChange={(e) => setBatch(e.target.value)} /></label>
        </div>
        {checking?.state === 'running' && <p role="status">{progress(checking)} <button className="underline" onClick={() => cancelTransfer(checking.id)}>Batal</button></p>}
        {result && <div role="status"><p className={result.failed || result.error ? 'text-warn' : ''}>{result.state === 'cancelled' ? 'Pengecekan dibatalkan.' : result.error ? errorText(result.error) : summary(result)}</p>
          {result.state === 'completed' && <p className="text-muted">Ini baru yang bisa dicek dari sini. Key, panjang teks, dan constraint dicek server waktu import.</p>}<Problems list={result.problems} word="Baris" /></div>}
      </div>
    </Modal>
  )
}
