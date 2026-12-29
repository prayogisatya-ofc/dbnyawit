import type { Job } from '../bindings/api'

/** States as people read them; the app itself compares the English keys. */
export const CONNECTION = { connected: 'tersambung', connecting: 'lagi menyambung', error: 'gagal tersambung', disconnected: 'terputus' }
export const JOB: Record<Job['state'], string> = {
  queued: 'Menunggu giliran', running: 'Lagi jalan', streaming: 'Menerima baris', 'cancel-requested': 'Sudah diminta stop, menunggu server',
  completed: 'Selesai', failed: 'Gagal', cancelled: 'Dibatalkan', 'unknown-outcome': 'Hasil belum pasti',
}
/** A decimal number the Indonesian way: 1.234,5 */
export const decimal = (n: number, digits: number) => n.toLocaleString('id-ID', { minimumFractionDigits: digits, maximumFractionDigits: digits })
