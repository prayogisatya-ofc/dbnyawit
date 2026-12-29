import type { Transfer } from '../../bindings/api'
import { useApp } from '../../stores/app'
import { openTool, showError, toast } from '../../stores/ui'
import { bytes, rowsText } from '../results/cells'

const DOING = { export: 'Mengekspor', import: 'Mengimpor ke', check: 'Mengecek untuk', scan: 'Mengecek file untuk', script: 'Menjalankan file di' }
/** SQL Server runs batches, the others single statements. */
export const units = (x: number, profileId: string) =>
  useApp.getState().profiles.find((p) => p.id === profileId)?.engine === 'sqlserver' ? n(x, 'batch', 'batch') : n(x, 'perintah', 'perintah')
const n = (x: number, one: string, many: string) => `${x.toLocaleString('id-ID')} ${x === 1 ? one : many}`

export function progress(t: Transfer): string {
  const what = t.kind === 'scan' || t.kind === 'script' ? units(t.rows, t.profileId) : rowsText(t.rows)
  return `${DOING[t.kind]} ${t.source}: ${what}, ${bytes(t.bytes)}${t.total > 0 ? ` dari ${bytes(t.total)} terbaca` : ''}`
}

/** What a finished import, check or script did, in one sentence. */
export function summary(t: Transfer): string {
  const unit = t.kind === 'script' ? `${units(t.rows, t.profileId)} dijalankan` : t.kind === 'check' ? n(t.rows, 'baris valid', 'baris valid') : n(t.rows, 'baris diimpor', 'baris diimpor')
  return t.state === 'completed' || t.failed ? `${unit}, ${t.failed.toLocaleString('id-ID')} gagal.` : `${unit}.`
}

export function report(t: Transfer) {
  if (t.kind === 'scan' || t.kind === 'check') return // shown by the dialog that started it
  if (t.kind === 'export') {
    if (t.state === 'cancelled') return toast('info', 'Export dibatalkan. File yang belum jadi sudah dihapus.')
    if (t.error) return showError(t.error)
    const notes = [...t.notes, t.guarded > 0 && `${t.guarded.toLocaleString('id-ID')} isi yang mirip rumus diberi tanda petik di depannya.`, t.shortened > 0 && `${t.shortened.toLocaleString('id-ID')} isi terpotong di file, karena lebih panjang dari yang dimuat atau dari batas formatnya. Export seluruh tabel ke CSV saja.`].filter(Boolean).join(' ')
    return toast(t.shortened ? 'warning' : 'info', `Berhasil mengekspor ${rowsText(t.rows)} (${bytes(t.bytes)}) ke ${t.path}`, notes || undefined)
  }
  if (t.state === 'completed' && !t.problems.length && !t.notes.length) return toast('info', summary(t))
  openTool({ kind: 'report', transfer: t })
}
