import { useEffect, useState } from 'react'
import { api, type Cell, type FullCell, type ResultColumn } from '../../bindings/api'
import { copy } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { showError, toast } from '../../stores/ui'
import { bytes, prettyJson } from './cells'

interface Props {
  jobId: string; result: number; row: number; col: number; column: ResultColumn; onClose: () => void
  known?: Cell // an unsaved value that the backend does not have
  onSave?: (text: string) => void
}

export function CellViewer({ jobId, result, row, col, column, onClose, known, onSave }: Props) {
  const [v, setV] = useState<FullCell | null>(() => {
    if (known !== undefined && known !== null && typeof known === 'object' && known.n === 0) known = ''
    return known === undefined || (known !== null && typeof known === 'object') ? null : { null: known === null, text: known ?? '', size: new TextEncoder().encode(known ?? '').length, complete: true }
  })
  const [pretty, setPretty] = useState(column.kind === 'json')
  const [draft, setDraft] = useState<string | null>(null)
  const have = v !== null
  useEffect(() => { if (!have) api.readCell(jobId, result, row, col).then(setV, showError) }, [have, jobId, result, row, col])
  const json = v && !v.null && column.kind !== 'binary' && /^\s*[[{]/.test(v.text) ? prettyJson(v.text) : null
  const text = v ? (v.null ? 'NULL' : pretty && json ? json : v.text) : ''
  return (
    <Modal title={column.name || '(no name)'} onClose={onClose} width={720} footer={<>
      {json && draft === null && <button className="btn mr-auto" aria-pressed={pretty} onClick={() => setPretty(!pretty)}>{pretty ? 'Show original' : 'Format JSON'}</button>}
      {draft === null ? <>
        {onSave && <button className="btn" disabled={!v?.complete} onClick={() => setDraft(v!.text)}>Edit</button>}
        {onSave && <button className="btn" onClick={() => void api.loadValue(column.kind === 'binary').then((t) => { if (t !== null) { onSave(t); onClose() } }, showError)}>Load from file…</button>}
        {known === undefined && <button className="btn" disabled={!v || v.null || !v.complete} onClick={() => void api.saveCell(jobId, result, row, col).then((p) => { if (p) toast('info', `Value saved to ${p}`) }, showError)}>Save to file…</button>}
        <button className="btn" disabled={!v} onClick={() => copy(v!.null ? 'NULL' : v!.text, 'Value')}>Copy value</button>
        <button className="btn btn-primary" data-autofocus onClick={onClose}>Close</button>
      </> : <>
        <button className="btn" onClick={() => setDraft(null)}>Cancel</button>
        <button className="btn btn-primary" onClick={() => { if (draft !== v?.text || v.null) onSave!(draft); onClose() }}>Keep change</button>
      </>}
    </>}>
      <p className="text-muted mb-2">{column.type}{v && !v.null && `, ${bytes(v.size)}`}{v && !v.complete && '. Only the first 1 MiB was loaded; export the table to get the complete value.'}</p>
      {draft === null
        ? <pre className={`h-80 overflow-auto p-2 bg-bg border border-line rounded font-mono text-xs whitespace-pre-wrap break-all select-text ${v?.null ? 'italic text-muted' : ''}`}>{v ? text : 'Loading…'}</pre>
        : <textarea autoFocus aria-label="New value" spellCheck={false} className="field h-80 font-mono text-xs block" value={draft} onChange={(e) => setDraft(e.target.value)} />}
    </Modal>
  )
}
