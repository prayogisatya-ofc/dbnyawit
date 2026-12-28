import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import { create } from 'zustand'

export interface MenuItem { label: string; run?: () => void; hint?: string; disabled?: boolean; why?: string; danger?: boolean; checked?: boolean }
export type MenuEntry = MenuItem | null // null is a separator

interface Open { x: number; y: number; items: MenuEntry[]; onClose?: () => void }
const useMenu = create<{ open: Open | null }>(() => ({ open: null }))

export function showMenu(x: number, y: number, items: MenuEntry[], onClose?: () => void) {
  useMenu.setState({ open: { x, y, items, onClose } })
}
export const closeMenu = () => {
  const o = useMenu.getState().open
  useMenu.setState({ open: null })
  o?.onClose?.()
}

function List({ x, y, items }: Open) {
  const ref = useRef<HTMLDivElement>(null)
  const [pos, setPos] = useState({ left: x, top: y })
  useLayoutEffect(() => {
    const r = ref.current!.getBoundingClientRect()
    setPos({ left: Math.max(4, Math.min(x, innerWidth - r.width - 4)), top: Math.max(4, Math.min(y, innerHeight - r.height - 4)) })
  }, [x, y, items])
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null
    ref.current?.querySelector<HTMLElement>('button:not(:disabled)')?.focus()
    return () => { if (document.activeElement === document.body) before?.focus?.() }
  }, [])
  const key = (e: KeyboardEvent) => {
    const all = [...ref.current!.querySelectorAll<HTMLElement>('button:not(:disabled)')]
    const i = all.indexOf(document.activeElement as HTMLElement)
    if (e.key === 'Escape' || e.key === 'Tab') closeMenu()
    else if (e.key === 'ArrowDown') all[(i + 1) % all.length]?.focus()
    else if (e.key === 'ArrowUp') all[(i - 1 + all.length) % all.length]?.focus()
    else return
    e.preventDefault()
    e.stopPropagation()
  }
  return (
    <div className="fixed inset-0 z-[55]" onMouseDown={(e) => { if (e.target === e.currentTarget) closeMenu() }} onContextMenu={(e) => { e.preventDefault(); closeMenu() }}>
      <div ref={ref} role="menu" onKeyDown={key} style={pos} className="absolute min-w-48 max-h-[80vh] overflow-auto py-1 bg-panel border border-line rounded-md shadow-md">
        {items.map((m, i) => m ? (
          <button key={i} role="menuitem" className={`menu-item ${m.danger ? 'text-danger' : ''}`} disabled={m.disabled} title={m.disabled ? m.why : undefined}
            onMouseEnter={(e) => e.currentTarget.focus()} onClick={() => { closeMenu(); m.run?.() }}>
            <span className="w-3" aria-hidden>{m.checked ? '✓' : ''}</span><span className="flex-1">{m.label}</span>{m.hint && <span className="text-muted pl-6 text-xs">{m.hint}</span>}
          </button>
        ) : <hr key={i} className="my-1 border-line" />)}
      </div>
    </div>
  )
}

export function MenuHost() {
  const open = useMenu((s) => s.open)
  return open ? <List key={`${open.x},${open.y},${open.items.length}`} {...open} /> : null
}
