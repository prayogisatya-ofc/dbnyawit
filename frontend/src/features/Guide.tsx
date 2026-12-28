import type { ReactNode } from 'react'
import guide from '../../../docs/user-guide.md?raw'
import { Modal } from '../components/Overlay'
import { openTool } from '../stores/ui'

/** **bold** and `code`; everything else stays plain text. */
const inline = (t: string): ReactNode[] => t.split(/(\*\*[^*]+\*\*|`[^`]+`)/).map((x, i) =>
  x.startsWith('**') ? <strong key={i}>{x.slice(2, -2)}</strong> : x.startsWith('`') ? <code key={i} className="font-mono text-xs bg-bg border border-line rounded px-1">{x.slice(1, -1)}</code> : x)

export function Guide() {
  return (
    <Modal title="User guide" width={760} onClose={() => openTool(null)} footer={<button className="btn btn-primary" data-autofocus onClick={() => openTool(null)}>Close</button>}>
      <div lang="id" className="h-[60vh] overflow-auto select-text leading-relaxed" tabIndex={0} aria-label="User guide text">
        {guide.split('\n').filter((l) => l.trim() && !l.startsWith('# ')).map((l, i) =>
          l.startsWith('### ') ? <h4 key={i} className="font-semibold mt-3 mb-1">{l.slice(4)}</h4>
          : l.startsWith('## ') ? <h3 key={i} className="font-semibold text-base mt-5 mb-1">{l.slice(3)}</h3>
          : l.startsWith('- ') ? <p key={i} className="pl-4 mb-1 relative before:content-['•'] before:absolute before:left-1">{inline(l.slice(2))}</p>
          : <p key={i} className="mb-2">{inline(l)}</p>)}
      </div>
    </Modal>
  )
}
