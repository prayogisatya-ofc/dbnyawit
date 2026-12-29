import { useState } from 'react'
import type { ExportOptions, Transfer } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { set } from '../../stores/app'
import { showError } from '../../stores/ui'

type Format = ExportOptions['format']
export interface ExportScope { id: string; label: string; table?: boolean; start: (o: ExportOptions) => Promise<Transfer | null> }

const NOTE: Record<Format, string> = {
  csv: 'NULL dan teks kosong tetap beda: teks kosong ditulis sebagai "".',
  xlsx: 'Tanggal dan angka lebih dari 15 digit ditulis sebagai teks, soalnya Excel bakal mengubahnya. Kalau lebih dari 1.048.576 baris, lanjut ke sheet berikutnya.',
  json: 'Angka lebih dari 15 digit ditulis sebagai teks, biar tidak dibulatkan program lain.',
  sql: 'Cuma untuk tabel ini. Trigger dan hak akses tidak ikut. Ini bukan backup.',
}

export function ExportDialog({ scopes, onClose }: { scopes: ExportScope[]; onClose: () => void }) {
  const [scope, setScope] = useState(scopes[0]!.id)
  const [o, setO] = useState<ExportOptions>({ format: 'csv', delimiter: ',', header: true, null: '', bom: false, raw: false, structure: true, data: true })
  const go = async () => {
    try {
      const t = await scopes.find((s) => s.id === scope)!.start(o)
      if (!t) return // file dialog cancelled
      set((s) => (s.transfers.some((x) => x.id === t.id) ? s : { transfers: [...s.transfers, t] }))
      onClose()
    } catch (e) {
      showError(e)
    }
  }
  const box = (k: 'header' | 'bom' | 'raw' | 'structure' | 'data', label: string) => (
    <label className="flex items-center gap-2"><input type="checkbox" checked={o[k]} onChange={(e) => setO({ ...o, [k]: e.target.checked })} />{label}</label>
  )
  return (
    <Modal title="Export" onClose={onClose} width={460} footer={<><button className="btn" onClick={onClose}>Batal</button><button className="btn btn-primary" disabled={o.format === 'sql' && !o.structure && !o.data} onClick={() => void go()}>Pilih file…</button></>}>
      <div className="flex flex-col gap-3">
        <fieldset className="flex flex-col gap-1.5"><legend className="label mb-1">Baris</legend>
          {scopes.map((s, i) => <label key={s.id} className="flex items-center gap-2"><input type="radio" name="scope" data-autofocus={i === 0 || undefined} checked={scope === s.id} onChange={() => { setScope(s.id); if (!s.table && o.format === 'sql') setO({ ...o, format: 'csv' }) }} />{s.label}</label>)}
        </fieldset>
        <label className="flex flex-col gap-1"><span className="label">Format</span>
          <select className="field" value={o.format} onChange={(e) => setO({ ...o, format: e.target.value as Format })}><option value="csv">CSV atau teks dipisah tab</option><option value="xlsx">Excel (.xlsx)</option><option value="json">JSON</option>{scopes.find((s) => s.id === scope)?.table && <option value="sql">Perintah SQL</option>}</select></label>
        {o.format === 'csv' && <div className="grid grid-cols-2 gap-3">
          <label className="flex flex-col gap-1"><span className="label">Pemisah</span>
            <select className="field" value={o.delimiter} onChange={(e) => setO({ ...o, delimiter: e.target.value })}><option value=",">Koma</option><option value=";">Titik koma</option><option value="tab">Tab</option><option value="|">Garis tegak (|)</option></select></label>
          <label className="flex flex-col gap-1"><span className="label">Teks untuk NULL</span><input className="field" value={o.null} placeholder="(kosong)" onChange={(e) => setO({ ...o, null: e.target.value })} /></label>
        </div>}
        {(o.format === 'csv' || o.format === 'xlsx') && box('header', 'Nama kolom di baris pertama')}
        {o.format === 'csv' && box('bom', 'Tambahkan byte order mark, biar Excel mengenali UTF-8')}
        {o.format === 'csv' && box('raw', 'Biarkan teks yang diawali = + - @ apa adanya')}
        {o.format === 'sql' && <>{box('structure', 'Definisi tabel')}{box('data', 'Baris sebagai perintah INSERT')}</>}
        <p className="text-muted">{NOTE[o.format]}</p>
        {o.format === 'csv' && o.raw && <p className="text-warn">Aplikasi spreadsheet bisa menjalankan teks seperti itu sebagai rumus. Pakai cuma untuk data yang kamu percaya.</p>}
      </div>
    </Modal>
  )
}
