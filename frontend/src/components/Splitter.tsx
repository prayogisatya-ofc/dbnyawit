import { useRef } from 'react'

/** A drag handle that also works with the arrow keys. value is in pixels or a ratio, as the caller defines. */
export function Splitter({ axis, label, onDrag, onEnd, onReset }: {
  axis: 'x' | 'y'; label: string; onDrag: (delta: number) => void; onEnd: () => void; onReset: () => void
}) {
  const last = useRef(0)
  const at = (e: { clientX: number; clientY: number }) => (axis === 'x' ? e.clientX : e.clientY)
  return (
    <div role="separator" tabIndex={0} aria-label={label} aria-orientation={axis === 'x' ? 'vertical' : 'horizontal'}
      className={`shrink-0 bg-line hover:bg-accent focus-visible:bg-accent ${axis === 'x' ? 'w-1 cursor-col-resize' : 'h-1 cursor-row-resize'}`}
      onPointerDown={(e) => { last.current = at(e); e.currentTarget.setPointerCapture(e.pointerId) }}
      onPointerMove={(e) => { if (e.currentTarget.hasPointerCapture(e.pointerId)) { onDrag(at(e) - last.current); last.current = at(e) } }}
      onPointerUp={onEnd} onDoubleClick={onReset}
      onKeyDown={(e) => {
        const d = { ArrowLeft: -16, ArrowUp: -16, ArrowRight: 16, ArrowDown: 16 }[e.key]
        if (d) { e.preventDefault(); onDrag(d); onEnd() }
      }} />
  )
}
