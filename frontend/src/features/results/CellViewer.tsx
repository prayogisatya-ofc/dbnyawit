import { useEffect, useState } from 'react'
import { api, type FullCell, type ResultColumn } from '../../bindings/api'
import { copy } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { showError } from '../../stores/ui'
import { bytes, prettyJson } from './cells'

export function CellViewer({ jobId, result, row, col, column, onClose }: { jobId: string; result: number; row: number; col: number; column: ResultColumn; onClose: () => void }) {
  const [v, setV] = useState<FullCell | null>(null)
  const [pretty, setPretty] = useState(column.kind === 'json')
  useEffect(() => { api.readCell(jobId, result, row, col).then(setV, showError) }, [jobId, result, row, col])
  const json = v && !v.null && column.kind !== 'binary' && /^\s*[[{]/.test(v.text) ? prettyJson(v.text) : null
  const text = v ? (v.null ? 'NULL' : pretty && json ? json : v.text) : ''
  return (
    <Modal title={column.name || '(no name)'} onClose={onClose} width={720} footer={<>
      {json && <button className="btn mr-auto" aria-pressed={pretty} onClick={() => setPretty(!pretty)}>{pretty ? 'Show original' : 'Format JSON'}</button>}
      <button className="btn" disabled={!v} onClick={() => copy(v!.null ? 'NULL' : v!.text, 'Value')}>Copy value</button>
      <button className="btn btn-primary" data-autofocus onClick={onClose}>Close</button>
    </>}>
      <p className="text-muted mb-2">{column.type}{v && !v.null && `, ${bytes(v.size)}`}{v && !v.complete && '. Only the first 1 MiB was loaded; export the table to get the complete value.'}</p>
      <pre className={`h-80 overflow-auto p-2 bg-bg border border-line rounded font-mono text-xs whitespace-pre-wrap break-all select-text ${v?.null ? 'italic text-muted' : ''}`}>{v ? text : 'Loading…'}</pre>
    </Modal>
  )
}
