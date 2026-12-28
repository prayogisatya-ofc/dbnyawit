import { useState } from 'react'
import type { ExportOptions, Transfer } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { set } from '../../stores/app'
import { showError } from '../../stores/ui'

type Format = ExportOptions['format']
export interface ExportScope { id: string; label: string; table?: boolean; start: (o: ExportOptions) => Promise<Transfer | null> }

const NOTE: Record<Format, string> = {
  csv: 'NULL and the empty text stay different: an empty text is written as "".',
  xlsx: 'Dates and numbers with more than 15 digits are written as text, because Excel would change them. More than 1,048,576 rows continue on further sheets.',
  json: 'Numbers with more than 15 digits are written as text, so that other programs do not round them.',
  sql: 'For this table only. Triggers and permissions are not included. This is not a backup.',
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
    <Modal title="Export" onClose={onClose} width={460} footer={<><button className="btn" onClick={onClose}>Cancel</button><button className="btn btn-primary" disabled={o.format === 'sql' && !o.structure && !o.data} onClick={() => void go()}>Choose file…</button></>}>
      <div className="flex flex-col gap-3">
        <fieldset className="flex flex-col gap-1.5"><legend className="label mb-1">Rows</legend>
          {scopes.map((s, i) => <label key={s.id} className="flex items-center gap-2"><input type="radio" name="scope" data-autofocus={i === 0 || undefined} checked={scope === s.id} onChange={() => { setScope(s.id); if (!s.table && o.format === 'sql') setO({ ...o, format: 'csv' }) }} />{s.label}</label>)}
        </fieldset>
        <label className="flex flex-col gap-1"><span className="label">Format</span>
          <select className="field" value={o.format} onChange={(e) => setO({ ...o, format: e.target.value as Format })}><option value="csv">CSV or tab-separated text</option><option value="xlsx">Excel workbook (.xlsx)</option><option value="json">JSON</option>{scopes.find((s) => s.id === scope)?.table && <option value="sql">SQL statements</option>}</select></label>
        {o.format === 'csv' && <div className="grid grid-cols-2 gap-3">
          <label className="flex flex-col gap-1"><span className="label">Delimiter</span>
            <select className="field" value={o.delimiter} onChange={(e) => setO({ ...o, delimiter: e.target.value })}><option value=",">Comma</option><option value=";">Semicolon</option><option value="tab">Tab</option><option value="|">Pipe</option></select></label>
          <label className="flex flex-col gap-1"><span className="label">Text for NULL</span><input className="field" value={o.null} placeholder="(empty field)" onChange={(e) => setO({ ...o, null: e.target.value })} /></label>
        </div>}
        {(o.format === 'csv' || o.format === 'xlsx') && box('header', 'Column names in the first row')}
        {o.format === 'csv' && box('bom', 'Add a byte order mark, so that Excel detects UTF-8')}
        {o.format === 'csv' && box('raw', 'Keep text that starts with = + - @ unchanged')}
        {o.format === 'sql' && <>{box('structure', 'Table definition')}{box('data', 'Rows as INSERT statements')}</>}
        <p className="text-muted">{NOTE[o.format]}</p>
        {o.format === 'csv' && o.raw && <p className="text-warn">A spreadsheet may run such text as a formula. Use this only for data you trust.</p>}
      </div>
    </Modal>
  )
}
