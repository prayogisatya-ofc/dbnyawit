import { useState } from 'react'
import type { CsvOptions, Transfer } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { set } from '../../stores/app'
import { showError } from '../../stores/ui'

export interface ExportScope { id: string; label: string; start: (o: CsvOptions) => Promise<Transfer | null> }

export function ExportDialog({ scopes, onClose }: { scopes: ExportScope[]; onClose: () => void }) {
  const [scope, setScope] = useState(scopes[0]!.id)
  const [o, setO] = useState<CsvOptions>({ delimiter: ',', header: true, null: '', bom: false, raw: false })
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
  const box = (k: 'header' | 'bom' | 'raw', label: string) => (
    <label className="flex items-center gap-2"><input type="checkbox" checked={o[k]} onChange={(e) => setO({ ...o, [k]: e.target.checked })} />{label}</label>
  )
  return (
    <Modal title="Export to CSV" onClose={onClose} width={460} footer={<><button className="btn" onClick={onClose}>Cancel</button><button className="btn btn-primary" onClick={() => void go()}>Choose file…</button></>}>
      <div className="flex flex-col gap-3">
        <fieldset className="flex flex-col gap-1.5"><legend className="label mb-1">Rows</legend>
          {scopes.map((s, i) => <label key={s.id} className="flex items-center gap-2"><input type="radio" name="scope" data-autofocus={i === 0 || undefined} checked={scope === s.id} onChange={() => setScope(s.id)} />{s.label}</label>)}
        </fieldset>
        <div className="grid grid-cols-2 gap-3">
          <label className="flex flex-col gap-1"><span className="label">Delimiter</span>
            <select className="field" value={o.delimiter} onChange={(e) => setO({ ...o, delimiter: e.target.value })}><option value=",">Comma</option><option value=";">Semicolon</option><option value="tab">Tab</option><option value="|">Pipe</option></select></label>
          <label className="flex flex-col gap-1"><span className="label">Text for NULL</span><input className="field" value={o.null} placeholder="(empty field)" onChange={(e) => setO({ ...o, null: e.target.value })} /></label>
        </div>
        {box('header', 'Column names in the first row')}
        {box('bom', 'Add a byte order mark, so that Excel detects UTF-8')}
        {box('raw', 'Keep text that starts with = + - @ unchanged')}
        {o.raw && <p className="text-warn">A spreadsheet may run such text as a formula. Use this only for data you trust.</p>}
      </div>
    </Modal>
  )
}
