import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { AlertTriangle, Info, OctagonAlert, X } from 'lucide-react'
import { dismiss, useUi, type Answer, type Dialog } from '../stores/ui'

/** Keeps Tab inside the element. */
function trap(e: KeyboardEvent<HTMLElement>) {
  if (e.key !== 'Tab') return
  const f = [...e.currentTarget.querySelectorAll<HTMLElement>('button,input,select,textarea,[tabindex="0"]')].filter((x) => !x.hasAttribute('disabled') && x.offsetParent !== null)
  const first = f[0], last = f[f.length - 1]
  if (!first || !last) return
  if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus() }
  else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus() }
}

export function Modal({ title, onClose, children, footer, width = 520, z = 40 }: {
  title: string; onClose: () => void; children: ReactNode; footer?: ReactNode; width?: number; z?: number
}) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null
    if (!ref.current?.contains(document.activeElement)) (ref.current?.querySelector<HTMLElement>('[data-autofocus]') ?? ref.current)?.focus()
    return () => before?.focus?.()
  }, [])
  return (
    <div className="fixed inset-0 grid grid-cols-[minmax(0,1fr)] place-items-center p-6 bg-black/40" style={{ zIndex: z }}>
      <div ref={ref} role="dialog" aria-modal="true" aria-label={title} tabIndex={-1}
        className="flex flex-col max-h-full bg-panel border border-line rounded-md outline-none" style={{ width, maxWidth: '100%' }}
        onKeyDown={(e) => { trap(e); if (e.key === 'Escape') { e.stopPropagation(); onClose() } }}>
        <header className="flex items-center h-10 px-4 border-b border-line shrink-0">
          <h2 className="font-semibold truncate flex-1">{title}</h2>
          <button className="tool px-1.5" aria-label="Tutup" onClick={onClose}><X size={16} /></button>
        </header>
        <div className="p-4 overflow-auto min-h-0">{children}</div>
        {footer && <footer className="flex justify-end gap-2 px-4 py-3 border-t border-line shrink-0">{footer}</footer>}
      </div>
    </div>
  )
}

function DialogBody({ d }: { d: Dialog & { resolve: (a: Answer) => void } }) {
  const [text, setText] = useState(d.input?.initial ?? '')
  const [checked, setChecked] = useState(false)
  const must = d.input?.mustEqual
  const blocked = must !== undefined && text !== must
  const main = d.choices.find((c) => c.kind === 'primary') ?? (d.input ? d.choices[d.choices.length - 1] : undefined)
  const end = (id: string) => d.resolve({ id, text, checked })
  const Icon = d.severity === 'danger' ? OctagonAlert : AlertTriangle
  return (
    <Modal z={50} title={d.title} onClose={() => end('cancel')} width={d.detail ? 640 : 480}
      footer={d.choices.map((c) => (
        <button key={c.id} className={`btn ${c.kind ? `btn-${c.kind}` : ''}`} disabled={blocked && c.id !== 'cancel'}
          data-autofocus={!d.input && c.id === (d.severity ? 'cancel' : main?.id) ? true : undefined} onClick={() => end(c.id)}>{c.label}</button>
      ))}>
      <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); if (main && !blocked) end(main.id) }}>
        <div className="flex gap-3">
          {d.severity && <Icon size={20} className={`shrink-0 ${d.severity === 'danger' ? 'text-danger' : 'text-warn'}`} aria-hidden />}
          {d.body && <p className="whitespace-pre-line select-text">{d.body}</p>}
        </div>
        {d.list && <ul className="list-disc pl-9">{d.list.map((x) => <li key={x}>{x}</li>)}</ul>}
        {d.detail && <pre className="max-h-72 overflow-auto p-2 bg-bg border border-line rounded font-mono text-xs select-text whitespace-pre-wrap break-words">{d.detail}</pre>}
        {d.input && (
          <label className="flex flex-col gap-1"><span className="label">{d.input.label}</span>
            <input className="field" data-autofocus type={d.input.type ?? 'text'} value={text} autoComplete="off" spellCheck={false} onChange={(e) => setText(e.target.value)} />
          </label>
        )}
        {d.checkbox && <label className="flex items-center gap-2"><input type="checkbox" checked={checked} onChange={(e) => setChecked(e.target.checked)} />{d.checkbox}</label>}
      </form>
    </Modal>
  )
}

export function DialogHost() {
  const d = useUi((s) => s.dialog)
  return d ? <DialogBody key={d.title + (d.body ?? '')} d={d} /> : null
}

export function Toasts() {
  const toasts = useUi((s) => s.toasts)
  return (
    <div className="toasts fixed right-3 bottom-9 z-[60] flex flex-col gap-2 w-96" role="status" aria-live="polite">
      {toasts.map((t) => (
        <div key={t.id} className="flex gap-2.5 p-3 bg-panel border border-line rounded-md shadow-sm">
          {t.severity === 'info' ? <Info size={16} className="text-accent shrink-0 mt-0.5" /> : <AlertTriangle size={16} className={`shrink-0 mt-0.5 ${t.severity === 'error' ? 'text-danger' : 'text-warn'}`} />}
          <div className="flex-1 min-w-0 break-words select-text">{t.text}{t.hint && <p className="text-muted mt-1">{t.hint}</p>}</div>
          <button className="tool h-5 px-0.5" aria-label="Tutup notifikasi" onClick={() => dismiss(t.id)}><X size={14} /></button>
        </div>
      ))}
    </div>
  )
}
