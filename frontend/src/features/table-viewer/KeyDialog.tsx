import { useEffect, useMemo, useState } from 'react'
import { api, type Cell, type Column } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { showError } from '../../stores/ui'
import { shared, suggest } from './rowKey'

interface Props {
  columns: Column[]; jobId: string; rowCount: number; initial: string[]; problem?: string
  onChoose: (key: string[]) => void; onClose: () => void
}

/** Asks which columns tell the rows of a table without a key apart. Nothing is sent to the server. */
export function KeyDialog({ columns, jobId, rowCount, initial, problem, onChoose, onClose }: Props) {
  const [rows, setRows] = useState<Cell[][] | null>(null)
  const [picked, setPicked] = useState<string[] | null>(initial.length ? initial : null)
  useEffect(() => {
    let on = true
    void (async () => {
      const out: Cell[][] = []
      while (out.length < rowCount) {
        const p = await api.readResultPage(jobId, 0, out.length, rowCount - out.length)
        if (!p.rows.length) break
        out.push(...p.rows)
      }
      if (on) setRows(out)
    })().catch((e) => { if (on) showError(e) })
    return () => { on = false }
  }, [jobId, rowCount])
  const repeats = useMemo(() => columns.map((_, i) => (rows ? shared(rows, [i]) : 0)), [columns, rows])
  const key = picked ?? (rows ? suggest(columns, rows) : [])
  const cols = key.map((n) => columns.findIndex((c) => c.name === n))
  const same = rows && key.length ? shared(rows, cols) : 0
  const usable = columns.filter((c) => c.matchable).map((c) => c.name)
  const toggle = (n: string) => setPicked(usable.filter((x) => (x === n ? !key.includes(x) : key.includes(x))))
  return (
    <Modal title="Pilih kolom acuan" onClose={onClose} footer={<>
      <button className="btn mr-auto" disabled={!rows || !usable.length} onClick={() => setPicked(usable)}>Pilih semua</button>
      <button className="btn" onClick={onClose}>Batal</button>
      <button className="btn btn-primary" disabled={!rows || !key.length} onClick={() => onChoose(key)}>Pakai acuan ini</button>
    </>}>
      <div className="flex flex-col gap-3">
        {problem && <p role="alert" className="text-danger select-text">{problem}</p>}
        <p>Tabel ini tidak punya primary key. Pilih kolom yang isinya membedakan tiap baris, supaya yang berubah cuma baris yang kamu maksud.</p>
        <div role="group" aria-label="Kolom acuan" className="max-h-72 overflow-auto border border-line rounded">
          {columns.map((c, i) => (
            <label key={c.name} className={`flex items-center gap-2 px-2.5 h-8 border-b border-line/60 last:border-b-0 ${c.matchable ? 'hover:bg-hover' : 'text-muted'}`}>
              <input type="checkbox" disabled={!c.matchable || !rows} checked={key.includes(c.name)} onChange={() => toggle(c.name)} />
              <span className="font-mono text-xs truncate">{c.name}</span><span className="text-muted text-xs truncate flex-1">{c.type}</span>
              <span className="text-muted text-xs whitespace-nowrap">{!c.matchable ? 'tidak bisa jadi acuan' : !rows ? '' : repeats[i] === 0 ? 'unik di halaman ini' : 'ada yang kembar'}</span>
            </label>
          ))}
        </div>
        <p role="status" className={same ? 'text-warn' : 'text-muted'}>
          {!rows ? 'Memeriksa baris yang tampil…' : !key.length ? 'Belum ada kolom yang dipilih.'
            : same ? `${same.toLocaleString('id-ID')} dari ${rows.length.toLocaleString('id-ID')} baris yang tampil belum bisa dibedakan dengan pilihan ini. Baris itu tidak akan bisa disimpan.`
              : `Pilihan ini membedakan semua ${rows.length.toLocaleString('id-ID')} baris yang tampil. Seluruh tabel dicek lagi waktu kamu menyimpan.`}
        </p>
        <p className="text-muted">Pilihan ini berlaku sampai DBNyawit ditutup. Struktur tabelnya tidak diubah.</p>
      </div>
    </Modal>
  )
}
