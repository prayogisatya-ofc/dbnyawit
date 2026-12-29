import { create } from 'zustand'
import { toError, type AppError, type InfoTable, type ObjectRef, type Transfer } from '../bindings/api'

export interface Choice { id: string; label: string; kind?: 'primary' | 'danger' }
export interface Dialog {
  title: string
  body?: string
  detail?: string // monospace block, for SQL
  list?: string[]
  severity?: 'warning' | 'danger'
  input?: { label: string; type?: 'password' | 'text'; mustEqual?: string; initial?: string }
  checkbox?: string
  choices: Choice[]
}
export interface Answer { id: string; text: string; checked: boolean }
export interface Toast { id: number; severity: 'info' | 'warning' | 'error'; text: string; hint?: string }

/** Larger windows; only one is open. */
export type Tool =
  | { kind: 'import'; profileId: string; ref: ObjectRef; path: string } | { kind: 'script'; path: string; profileId: string; database: string }
  | { kind: 'plan'; table: InfoTable } | { kind: 'sessions'; profileId: string } | { kind: 'diagram'; profileId: string; database: string; schema: string }
  | { kind: 'compose'; profileId: string; database: string; schema: string; table?: string }
  | { kind: 'palette' } | { kind: 'saved' } | { kind: 'guide' } | { kind: 'report'; transfer: Transfer }

interface UiState {
  tool: Tool | null
  dialog: (Dialog & { resolve: (a: Answer) => void }) | null
  toasts: Toast[]
  panel: null | 'settings' | 'history' | 'shortcuts'
}
export const useUi = create<UiState>(() => ({ dialog: null, toasts: [], panel: null, tool: null }))
export const openTool = (tool: Tool | null) => useUi.setState({ tool })

const queue: (() => void)[] = []

/** Shows one modal at a time and resolves with the chosen button. Escape gives id "cancel". */
export function ask(d: Dialog): Promise<Answer> {
  return new Promise((done) => {
    const show = () =>
      useUi.setState({
        dialog: { ...d, resolve: (a) => { useUi.setState({ dialog: null }); done(a); setTimeout(() => queue.shift()?.()) } },
      })
    if (useUi.getState().dialog) queue.push(show)
    else show()
  })
}

export const CANCEL: Choice = { id: 'cancel', label: 'Batal' }

let seq = 0
export function toast(severity: Toast['severity'], text: string, hint?: string): number {
  const id = ++seq
  useUi.setState((s) => ({ toasts: [...s.toasts.filter((t) => t.text !== text || t.hint !== hint).slice(-3), { id, severity, text, hint }] }))
  if (severity !== 'error') setTimeout(() => dismiss(id), 6000)
  return id
}
export function dismiss(id: number) {
  useUi.setState((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }))
}
export function showError(e: unknown) {
  const x: AppError = toError(e)
  toast('error', x.engineCode ? `${x.message} (${x.engineCode})` : x.message, [x.hint, x.help].filter(Boolean).join(' ') || undefined)
}
