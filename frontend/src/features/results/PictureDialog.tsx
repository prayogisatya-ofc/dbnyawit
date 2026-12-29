import { useEffect, useRef, useState } from 'react'
import { api, copyPicture } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { showError, toast } from '../../stores/ui'
import { draw, MAX_COLS, MAX_ROWS, toBlob, toPng, type Table } from './picture'

/** Shows the picture first: it holds real data, and a chat keeps it for good. */
export function PictureDialog({ columns, rows, picked, name, onClose }: {
  columns: Table['columns']; rows: Table['rows']; picked: { rows: number; cols: number }; name: string; onClose: () => void
}) {
  const [title, setTitle] = useState(name)
  const canvas = useRef<HTMLCanvasElement>(null)
  const cut = [rows.length < picked.rows && `${rows.length} dari ${picked.rows.toLocaleString('id-ID')} baris`, columns.length < picked.cols && `${columns.length} dari ${picked.cols} kolom`].filter(Boolean).join(' dan ')
  useEffect(() => {
    draw(canvas.current!, { title: title.trim(), columns, rows, note: rows.length < picked.rows ? `${rows.length} dari ${picked.rows.toLocaleString('id-ID')} baris` : `${rows.length} baris` })
  }, [title, columns, rows, picked.rows])
  const send = async () => {
    try {
      await copyPicture(toBlob(toPng(canvas.current!)))
      toast('info', 'Gambarnya disalin. Buka WhatsApp, lalu tekan Ctrl+V di kolom chat.')
      onClose()
    } catch {
      toast('warning', 'Gambarnya tidak bisa disalin di komputer ini.', 'Klik Simpan PNG, lalu kirim filenya.')
    }
  }
  const save = async () => {
    const p = await api.savePicture(title.trim() || 'tabel', toPng(canvas.current!))
    if (p) { toast('info', `Gambar disimpan ke ${p}`); onClose() }
  }
  return (
    <Modal title="Salin buat WhatsApp" width={820} onClose={onClose} footer={<>
      <button className="btn" onClick={onClose}>Batal</button><button className="btn" onClick={() => void save().catch(showError)}>Simpan PNG…</button>
      <button className="btn btn-primary" data-autofocus onClick={() => void send()}>Salin gambar</button></>}>
      <label className="flex flex-col gap-1 mb-3"><span className="label">Judul (boleh kosong)</span><input className="field" value={title} maxLength={120} onChange={(e) => setTitle(e.target.value)} /></label>
      <div className="overflow-auto max-h-[48vh] p-3 rounded border border-line bg-bg"><canvas ref={canvas} role="img" aria-label="Pratinjau gambar" className="max-w-full h-auto" /></div>
      <p className="mt-3 text-muted">{cut && <>Cuma {cut} yang digambar, biar tetap terbaca di HP (maksimal {MAX_ROWS} baris dan {MAX_COLS} kolom). </>}Cek dulu isinya. Kalau ada data pribadi, pilih kolom yang perlu saja sebelum menyalin.</p>
    </Modal>
  )
}
