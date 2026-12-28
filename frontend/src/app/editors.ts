import type { Text } from '@codemirror/state'
import type { EditorView } from '@codemirror/view'

// CodeMirror owns the text of a tab; React only knows whether it is dirty.
interface Entry { view: EditorView; saved: Text }
const editors = new Map<string, Entry>()

export const registerEditor = (id: string, view: EditorView) => editors.set(id, { view, saved: view.state.doc })
export const forgetEditor = (id: string) => editors.delete(id)
export const editorOf = (id: string) => editors.get(id)?.view
export const markSaved = (id: string) => {
  const e = editors.get(id)
  if (e) e.saved = e.view.state.doc
}
export const isClean = (id: string, doc: Text) => editors.get(id)?.saved.eq(doc) ?? true
