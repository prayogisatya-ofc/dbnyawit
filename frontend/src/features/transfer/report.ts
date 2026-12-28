import type { Transfer } from '../../bindings/api'
import { useApp } from '../../stores/app'
import { openTool, showError, toast } from '../../stores/ui'
import { bytes, rowsText } from '../results/cells'

const DOING = { export: 'Exporting', import: 'Importing into', check: 'Checking for', scan: 'Checking file for', script: 'Running file on' }
/** SQL Server runs batches, the others single statements. */
export const units = (x: number, profileId: string) =>
  useApp.getState().profiles.find((p) => p.id === profileId)?.engine === 'sqlserver' ? n(x, 'batch', 'batches') : n(x, 'statement', 'statements')
const n = (x: number, one: string, many: string) => `${x.toLocaleString()} ${x === 1 ? one : many}`

export function progress(t: Transfer): string {
  const what = t.kind === 'scan' || t.kind === 'script' ? units(t.rows, t.profileId) : rowsText(t.rows)
  return `${DOING[t.kind]} ${t.source}: ${what}, ${bytes(t.bytes)}${t.total > 0 ? ` of ${bytes(t.total)} read` : ''}`
}

/** What a finished import, check or script did, in one sentence. */
export function summary(t: Transfer): string {
  const unit = t.kind === 'script' ? `${units(t.rows, t.profileId)} run` : t.kind === 'check' ? n(t.rows, 'valid row', 'valid rows') : n(t.rows, 'row imported', 'rows imported')
  return t.state === 'completed' || t.failed ? `${unit}, ${t.failed.toLocaleString()} failed.` : `${unit}.`
}

export function report(t: Transfer) {
  if (t.kind === 'scan' || t.kind === 'check') return // shown by the dialog that started it
  if (t.kind === 'export') {
    if (t.state === 'cancelled') return toast('info', 'Export cancelled. The unfinished file was removed.')
    if (t.error) return showError(t.error)
    const notes = [...t.notes, t.guarded > 0 && `${t.guarded.toLocaleString()} values that look like formulas were prefixed with an apostrophe.`, t.shortened > 0 && `${t.shortened.toLocaleString()} values are cut off in the file, because they are longer than what was loaded or than the format allows. Export the whole table to CSV instead.`].filter(Boolean).join(' ')
    return toast(t.shortened ? 'warning' : 'info', `Exported ${rowsText(t.rows)} (${bytes(t.bytes)}) to ${t.path}`, notes || undefined)
  }
  if (t.state === 'completed' && !t.problems.length && !t.notes.length) return toast('info', summary(t))
  openTool({ kind: 'report', transfer: t })
}
