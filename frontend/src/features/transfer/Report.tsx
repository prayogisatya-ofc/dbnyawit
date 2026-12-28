import type { Problem, Transfer } from '../../bindings/api'
import { copy } from '../../app/actions'
import { Modal } from '../../components/Overlay'
import { errorText } from '../../stores/app'
import { openTool } from '../../stores/ui'
import { summary } from './report'

export function Problems({ list, word }: { list: Problem[]; word: string }) {
  if (!list.length) return null
  return <div className="mt-2 max-h-56 overflow-auto border border-line rounded p-2 font-mono text-xs select-text">
    {list.map((p, i) => <p key={i} className="whitespace-pre-wrap break-words">{word} {p.line}: {p.text}</p>)}{list.length >= 100 && <p className="text-muted">Only the first 100 are listed.</p>}</div>
}

export function Report({ t }: { t: Transfer }) {
  const word = t.kind === 'script' ? 'Line' : 'Row'
  const title = `${t.kind === 'script' ? 'SQL file' : 'Import'} ${{ completed: 'finished', failed: 'failed', cancelled: 'cancelled', running: 'running' }[t.state]}`
  const all = [summary(t), t.error ? errorText(t.error) : '', ...t.notes, ...t.problems.map((p) => `${word} ${p.line}: ${p.text}`)].filter(Boolean).join('\n')
  return (
    <Modal title={title} width={640} onClose={() => openTool(null)} footer={<><button className="btn mr-auto" onClick={() => copy(all, 'Report')}>Copy report</button><button className="btn btn-primary" data-autofocus onClick={() => openTool(null)}>Close</button></>}>
      <p className="text-muted break-all select-text mb-2">{t.path}</p>
      <p>{summary(t)}</p>
      {t.error && <p className="text-danger whitespace-pre-line select-text mt-2">{errorText(t.error)}</p>}
      {t.notes.map((x) => <p key={x} className="mt-2">{x}</p>)}
      <Problems list={t.problems} word={word} />
    </Modal>
  )
}
