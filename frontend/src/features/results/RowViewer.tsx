import { useEffect, useState } from 'react'
import { api, type Cell, type ResultColumn } from '../../bindings/api'
import { Modal } from '../../components/Overlay'
import { showError } from '../../stores/ui'
import { cellText } from './cells'

/** One loaded row, a line per column. */
export function RowViewer({ jobId, result, columns, first, count, base, onClose }: { jobId: string; result: number; columns: ResultColumn[]; first: number; count: number; base: number; onClose: () => void }) {
  const [at, setAt] = useState(first)
  const [row, setRow] = useState<Cell[] | null>(null)
  useEffect(() => {
    let on = true
    api.readResultPage(jobId, result, at, 1).then((p) => { if (on) setRow(p.rows[0] ?? null) }, showError)
    return () => { on = false }
  }, [jobId, result, at])
  const [q, setQ] = useState('')
  return (
    <Modal title={`Row ${(base + at + 1).toLocaleString()}`} width={760} onClose={onClose} footer={<>
      <button className="btn" disabled={at === 0} onClick={() => setAt(at - 1)}>Previous row</button><button className="btn mr-auto" disabled={at >= count - 1} onClick={() => setAt(at + 1)}>Next row</button>
      <button className="btn btn-primary" onClick={onClose}>Close</button></>}>
      <input className="field mb-3" data-autofocus aria-label="Filter columns" placeholder="Filter columns" value={q} onChange={(e) => setQ(e.target.value)} />
      <dl className="h-96 overflow-auto border border-line rounded font-mono text-xs">
        {columns.map((c, i) => (c.name.toLowerCase().includes(q.toLowerCase()) ? (
          <div key={i} className="flex border-b border-line"><dt className="w-56 shrink-0 px-2 py-1 border-r border-line bg-bg truncate" title={`${c.name}\n${c.type}`}>{c.name || '(no name)'}</dt>
            <dd className={`flex-1 min-w-0 px-2 py-1 whitespace-pre-wrap break-all select-text ${row?.[i] === null ? 'text-muted italic' : ''}`}>{row ? cellText(row[i] ?? null) : ''}</dd></div>) : null))}
      </dl>
    </Modal>
  )
}
